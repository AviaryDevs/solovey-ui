//go:build !minimal

package remote

import (
	"context"
	"encoding/json"

	feature "github.com/AviaryDevs/solovey-component-remote-outbound-subscriptions/domain"
	shared "github.com/AviaryDevs/solovey-runtime/core/failover"
	coreruntime "github.com/AviaryDevs/solovey-runtime/core/runtime"
	"gorm.io/gorm"
)

type tempCoreCheckConfig struct {
	Outbounds []json.RawMessage
	CheckTags []string
}

func CheckConnection(ctx context.Context, db *gorm.DB, id uint, target string) (*CheckResult, error) {
	return feature.CheckConnection(ctx, &backendStore{db: db}, id, target)
}
func CheckSubscription(ctx context.Context, db *gorm.DB, subscriptionID uint, target string) ([]CheckResult, error) {
	return feature.CheckSubscription(ctx, &backendStore{db: db}, subscriptionID, target)
}
func CheckAll(ctx context.Context, db *gorm.DB, target string) ([]CheckResult, error) {
	return feature.CheckAll(ctx, &backendStore{db: db}, target)
}
func CheckConnectionRecords(ctx context.Context, connections []RemoteOutboundConnection, target string) []CheckResult {
	return feature.CheckConnectionRecordsWithDB(ctx, &backendStore{}, connections, target)
}
func CheckConnectionRecordsWithDB(ctx context.Context, db *gorm.DB, connections []RemoteOutboundConnection, target string) []CheckResult {
	return feature.CheckConnectionRecordsWithDB(ctx, &backendStore{db: db}, connections, target)
}
func CheckConnectionRecordWithDB(ctx context.Context, db *gorm.DB, connection RemoteOutboundConnection, target string) *CheckResult {
	return feature.CheckConnectionRecordWithDB(ctx, &backendStore{db: db}, connection, target)
}
func CheckConnectionWithTempCoreDB(ctx context.Context, db *gorm.DB, connection RemoteOutboundConnection, target string) (result coreruntime.CheckOutboundResult) {
	defer func() {
		if recovered := recover(); recovered != nil {
			result = coreruntime.CheckOutboundResult{Error: coreruntime.CheckOutboundErrorFailed}
		}
	}()
	checkConfig, err := checkTempCoreConfig(db, connection)
	if err != nil {
		return coreruntime.CheckOutboundResult{Error: coreruntime.ClassifyOutboundCheckError(err)}
	}
	return coreruntime.CheckTemporaryOutbounds(ctx, checkConfig.Outbounds, feature.UniqueCheckTags(checkConfig.CheckTags), target)
}
func checkOutbounds(db *gorm.DB, connection RemoteOutboundConnection) ([]json.RawMessage, error) {
	checkConfig, err := checkTempCoreConfig(db, connection)
	if err != nil {
		return nil, err
	}
	return checkConfig.Outbounds, nil
}
func checkTempCoreConfig(db *gorm.DB, connection RemoteOutboundConnection) (tempCoreCheckConfig, error) {
	if db == nil || !remoteConnectionIsGroup(connection) || connection.SubscriptionId == 0 {
		outbounds, err := checkConnectionOutboundConfigs(connection, nil)
		if err != nil {
			return tempCoreCheckConfig{}, err
		}
		return tempCoreCheckConfig{
			Outbounds: outbounds,
			CheckTags: []string{connection.OutboundTag},
		}, nil
	}
	connections, err := groupCheckConnections(db, connection)
	if err != nil {
		return tempCoreCheckConfig{}, err
	}
	tagMap := remoteConnectionTagMap(connections)
	checkTags := groupCheckTags(connection, connections, tagMap)
	result := make([]json.RawMessage, 0, len(connections))
	for _, item := range connections {
		if len(checkTags) > 0 && remoteConnectionIsGroup(item) {
			continue
		}
		outbounds, err := checkConnectionOutboundConfigs(item, tagMap)
		if err != nil {
			return tempCoreCheckConfig{}, err
		}
		result = append(result, outbounds...)
	}
	return tempCoreCheckConfig{
		Outbounds: result,
		CheckTags: checkTags,
	}, nil
}
func checkConnectionOutboundConfigs(connection RemoteOutboundConnection, tagMap map[string]string) ([]json.RawMessage, error) {
	outbound, err := ConnectionOutboundConfig(connection)
	if err != nil {
		return nil, err
	}
	if tagMap != nil {
		outbound, err = connectionOutboundConfig(connection, tagMap)
	}
	if err != nil {
		return nil, err
	}
	if connection.Type != shared.FailoverType {
		return []json.RawMessage{outbound}, nil
	}
	var options json.RawMessage
	if err := json.Unmarshal(outbound, &options); err != nil {
		return nil, err
	}
	options = connection.Options
	if tagMap != nil {
		payload := map[string]any{}
		if err := json.Unmarshal(outbound, &payload); err != nil {
			return nil, err
		}
		delete(payload, "type")
		delete(payload, "tag")
		options, err = json.Marshal(payload)
		if err != nil {
			return nil, err
		}
	}
	return shared.AssembleOutbounds(connection.OutboundTag, options, shared.DirectTag)
}
