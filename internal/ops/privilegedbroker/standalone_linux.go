//go:build linux

package privilegedbroker

import (
	"errors"
	"net"
	"os/user"
	"path/filepath"
	"strconv"
	"sync"

	"github.com/AviaryDevs/solovey-platform/brokertransport"
)

func openStandaloneListeners(socketRoot string, socketGID uint32) (*ListenerSet, error) {
	if socketGID == 0 {
		var err error
		socketGID, err = lookupBrokerGroup()
		if err != nil {
			return nil, err
		}
	}
	mainSocket, err := brokertransport.BindOwnedSocket(socketRoot, filepath.Base(DefaultSocketPath), socketGID)
	if err != nil {
		return nil, err
	}
	proofSocket, err := brokertransport.BindOwnedSocket(socketRoot, filepath.Base(ProofSocketPath), socketGID)
	if err != nil {
		_ = mainSocket.Close()
		return nil, err
	}
	if err := brokertransport.VerifySocketDirectory(socketRoot, socketGID); err != nil {
		_ = mainSocket.Close()
		_ = proofSocket.Close()
		return nil, err
	}
	set := &ListenerSet{Listeners: map[Role]*net.UnixListener{
		RolePanel: mainSocket.Listener(), RoleSSHProof: proofSocket.Listener(),
	}}
	var once sync.Once
	set.close = func() error {
		var closeErr error
		once.Do(func() { closeErr = errors.Join(mainSocket.Close(), proofSocket.Close()) })
		return closeErr
	}
	return set, nil
}

func lookupBrokerGroup() (uint32, error) {
	group, err := user.LookupGroup("solovey-ui")
	if err != nil {
		return 0, errors.New("standalone broker socket group is unavailable")
	}
	gid, err := strconv.ParseUint(group.Gid, 10, 32)
	if err != nil || gid == 0 {
		return 0, errors.New("standalone broker socket group identity is malformed")
	}
	return uint32(gid), nil
}
