// Package openwrtmount models the pinned fstools pivot without a real mount.
package openwrtmount

import "github.com/AviaryDevs/solovey-ui/internal/ops/mountevidence"

const FSTools = "36 25 0:32 / / rw,relatime - overlay overlayfs:/overlay rw,lowerdir=/rom,upperdir=/overlay/upper,workdir=/overlay/work\n" +
	"40 36 7:0 / /overlay rw,relatime - f2fs /dev/loop0 rw\n" +
	"41 36 0:41 / /tmp rw,nosuid,nodev - tmpfs tmpfs rw,size=16384k\n"

func Observe(data string) func(string) (mountevidence.Fact, error) {
	return func(target string) (mountevidence.Fact, error) {
		fact, err := mountevidence.Parse([]byte(data), target)
		if err != nil {
			return mountevidence.Fact{}, err
		}
		magic := int64(0xEF53)
		switch fact.Filesystem {
		case "overlay":
			magic = 0x794c7630
		case "tmpfs":
			magic = 0x01021994
		case "f2fs":
			magic = 0xF2F52010
		}
		return mountevidence.BindStatfs(fact, target, false, magic)
	}
}

func ObserveLabel(observe func(string) (mountevidence.Fact, error), visibility string) func(string) (mountevidence.OverlayLabelFact, error) {
	return func(label string) (mountevidence.OverlayLabelFact, error) {
		fact := mountevidence.OverlayLabelFact{Label: label, Visibility: visibility}
		if visibility == mountevidence.OverlayLabelVisible {
			mount, err := observe(label)
			if err != nil {
				return mountevidence.OverlayLabelFact{}, err
			}
			fact.Mount = mount
		}
		return fact, fact.Seal()
	}
}
