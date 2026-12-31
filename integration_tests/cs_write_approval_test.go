package integrationtests

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/enbility/eebus-go/features/server"
	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/spine"
	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// the approval callbacks run on goroutines of their own
const callbackTime = 50 * time.Millisecond

type csWriteSetup struct {
	*csDeviceConfigurationApprovalSetup

	loadControl spineapi.FeatureLocalInterface

	consumptionLimit, productionLimit                  *model.LoadControlLimitIdType
	failsafeConsumption, failsafeProduction, failsafeD *model.DeviceConfigurationKeyIdType
}

func newCSWriteSetup(t *testing.T) *csWriteSetup {
	t.Helper()

	s := &csWriteSetup{csDeviceConfigurationApprovalSetup: newCSDeviceConfigurationApprovalSetup(t)}
	s.loadControl = s.localFeature.Entity().FeatureOfTypeAndRole(model.FeatureTypeTypeLoadControl, model.RoleTypeServer)

	lc, err := server.NewLoadControl(s.localFeature.Entity())
	require.NoError(t, err)
	limitId := func(direction model.EnergyDirectionType) *model.LoadControlLimitIdType {
		descriptions, err := lc.GetLimitDescriptionsForFilter(model.LoadControlLimitDescriptionDataType{LimitDirection: &direction})
		require.NoError(t, err)
		require.Len(t, descriptions, 1)
		return descriptions[0].LimitId
	}
	s.consumptionLimit = limitId(model.EnergyDirectionTypeConsume)
	s.productionLimit = limitId(model.EnergyDirectionTypeProduce)

	keyId := func(name model.DeviceConfigurationKeyNameType) *model.DeviceConfigurationKeyIdType {
		descriptions, err := s.deviceConfig.GetKeyValueDescriptionsForFilter(model.DeviceConfigurationKeyValueDescriptionDataType{KeyName: &name})
		require.NoError(t, err)
		require.Len(t, descriptions, 1)
		return descriptions[0].KeyId
	}
	s.failsafeConsumption = keyId(model.DeviceConfigurationKeyNameTypeFailsafeConsumptionActivePowerLimit)
	s.failsafeProduction = keyId(model.DeviceConfigurationKeyNameTypeFailsafeProductionActivePowerLimit)
	s.failsafeD = s.failsafeDuration.KeyId

	return s
}

func (s *csWriteSetup) write(t *testing.T, feature spineapi.FeatureLocalInterface, counter model.MsgCounterType, cmd model.CmdType, partial, del *model.FilterType) {
	t.Helper()

	err := feature.HandleMessage(&spineapi.Message{
		RequestHeader: &model.HeaderType{
			AddressSource:      s.remoteFeature.Address(),
			AddressDestination: feature.Address(),
			MsgCounter:         &counter,
			AckRequest:         util.Ptr(true),
		},
		CmdClassifier: model.CmdClassifierTypeWrite,
		FeatureRemote: s.remoteFeature,
		DeviceRemote:  s.remoteFeature.Device(),
		EntityRemote:  s.remoteFeature.Entity(),
		Cmd:           cmd,
		FilterPartial: partial,
		FilterDelete:  del,
	})
	require.Nil(t, err)
	time.Sleep(callbackTime)
}

func (s *csWriteSetup) approve(counter model.MsgCounterType) {
	s.lpc.ApproveOrDenyConsumptionLimit(counter, true, "")
	s.lpp.ApproveOrDenyProductionLimit(counter, true, "")
	s.lpc.ApproveOrDenyDeviceConfiguration(counter, true, "")
	s.lpp.ApproveOrDenyDeviceConfiguration(counter, true, "")
}

func stored(t *testing.T, feature spineapi.FeatureLocalInterface, function model.FunctionType) string {
	t.Helper()

	data, err := json.Marshal(feature.DataCopy(function))
	require.NoError(t, err)
	return string(data)
}

func limits(entries ...model.LoadControlLimitDataType) model.CmdType {
	return model.CmdType{LoadControlLimitListData: &model.LoadControlLimitListDataType{LoadControlLimitData: entries}}
}

func limit(id *model.LoadControlLimitIdType, value float64) model.LoadControlLimitDataType {
	return model.LoadControlLimitDataType{LimitId: id, IsLimitActive: util.Ptr(true), Value: model.NewScaledNumberType(value)}
}

func configs(entries ...model.DeviceConfigurationKeyValueDataType) model.CmdType {
	return model.CmdType{DeviceConfigurationKeyValueListData: &model.DeviceConfigurationKeyValueListDataType{DeviceConfigurationKeyValueData: entries}}
}

func config(id *model.DeviceConfigurationKeyIdType, value float64) model.DeviceConfigurationKeyValueDataType {
	return model.DeviceConfigurationKeyValueDataType{
		KeyId: id,
		Value: &model.DeviceConfigurationKeyValueValueType{ScaledNumber: model.NewScaledNumberType(value)},
	}
}

// A write is only applied with the decision of the application, also if the
// remote device repeats the message counter while the first write is pending
func TestCSWriteWithPendingMessageCounterIsDenied(t *testing.T) {
	t.Run("limit", func(t *testing.T) {
		s := newCSWriteSetup(t)
		before := stored(t, s.loadControl, model.FunctionTypeLoadControlLimitListData)

		partial := model.NewFilterTypePartial()
		s.write(t, s.loadControl, 7, limits(limit(s.consumptionLimit, 5000)), partial, nil)
		require.Len(t, s.lpc.PendingConsumptionLimits(), 1)
		s.write(t, s.loadControl, 7, limits(limit(s.consumptionLimit, 9000)), partial, nil)

		assert.Equal(t, before, stored(t, s.loadControl, model.FunctionTypeLoadControlLimitListData))

		s.approve(7)
		assert.Equal(t, before, stored(t, s.loadControl, model.FunctionTypeLoadControlLimitListData))

		// the next one is handled as usual
		s.write(t, s.loadControl, 8, limits(limit(s.consumptionLimit, 6000)), partial, nil)
		s.approve(8)
		value, err := s.lpc.ConsumptionLimit()
		assert.NoError(t, err)
		assert.Equal(t, 6000.0, value.Value)
	})

	t.Run("configuration", func(t *testing.T) {
		s := newCSWriteSetup(t)
		before := stored(t, s.localFeature, model.FunctionTypeDeviceConfigurationKeyValueListData)

		partial := model.NewFilterTypePartial()
		s.write(t, s.localFeature, 7, configs(config(s.failsafeConsumption, 5000)), partial, nil)
		require.Len(t, s.lpc.PendingDeviceConfigurations(), 1)
		s.write(t, s.localFeature, 7, configs(config(s.failsafeConsumption, 9000)), partial, nil)

		assert.Equal(t, before, stored(t, s.localFeature, model.FunctionTypeDeviceConfigurationKeyValueListData))
	})
}

// After a reconnect the remote device counts its messages from the start
func TestCSWriteWithMessageCounterOfPreviousConnection(t *testing.T) {
	s := newCSWriteSetup(t)
	partial := model.NewFilterTypePartial()

	// never answered
	s.write(t, s.loadControl, 7, limits(limit(s.consumptionLimit, 5000)), partial, nil)
	s.write(t, s.localFeature, 8, configs(config(s.failsafeConsumption, 5000)), partial, nil)

	// spine-go forgets the approvals of a closed connection, another SKI has the same effect
	remoteDevice := spine.NewDeviceRemote(s.localFeature.Device(), "AnotherRemoteSki", spine.NewSender(&WriteMessageHandler{}))
	remoteEntity := spine.NewEntityRemote(remoteDevice, model.EntityTypeTypeGridGuard, spine.NewAddressEntityType([]uint{1}))
	remoteDevice.AddEntity(remoteEntity)
	s.remoteFeature = spine.NewFeatureRemote(1, remoteEntity, model.FeatureTypeTypeGeneric, model.RoleTypeClient)
	remoteEntity.AddFeature(s.remoteFeature)

	s.write(t, s.loadControl, 7, limits(limit(s.consumptionLimit, 9000)), partial, nil)
	assert.Equal(t, 9000.0, s.lpc.PendingConsumptionLimits()[7].Value)
	value, err := s.lpc.ConsumptionLimit()
	assert.NoError(t, err)
	assert.Equal(t, 0.0, value.Value)

	s.write(t, s.localFeature, 8, configs(config(s.failsafeConsumption, 9000)), partial, nil)
	pending := s.lpc.PendingDeviceConfigurations()[8]
	require.Len(t, pending, 1)
	assert.Equal(t, 9000.0, pending[0].Value.ScaledNumber.GetValue())
}

// The application decides on the entries it is told about, so a write that
// changes more than that is not applied, even if everything pending is approved
func TestCSWriteChangingMoreThanItsEntries(t *testing.T) {
	unknownKey := util.Ptr(model.DeviceConfigurationKeyIdType(77))
	unknownLimit := util.Ptr(model.LoadControlLimitIdType(77))

	selectKey := func(id *model.DeviceConfigurationKeyIdType) *model.FilterType {
		return &model.FilterType{
			DeviceConfigurationKeyValueListDataSelectors: &model.DeviceConfigurationKeyValueListDataSelectorsType{KeyId: id},
		}
	}
	deleteValue := func(id *model.DeviceConfigurationKeyIdType) *model.FilterType {
		filter := selectKey(id)
		filter.DeviceConfigurationKeyValueDataElements = &model.DeviceConfigurationKeyValueDataElementsType{
			Value: &model.DeviceConfigurationKeyValueValueElementsType{},
		}
		return filter
	}
	selectLimit := func(id *model.LoadControlLimitIdType) *model.FilterType {
		return &model.FilterType{LoadControlLimitListDataSelectors: &model.LoadControlLimitListDataSelectorsType{LimitId: id}}
	}
	deleteLimit := func(id *model.LoadControlLimitIdType, elements *model.LoadControlLimitDataElementsType) *model.FilterType {
		filter := selectLimit(id)
		filter.LoadControlLimitDataElements = elements
		return filter
	}
	period := &model.LoadControlLimitDataElementsType{TimePeriod: &model.TimePeriodElementsType{}}
	partial := model.NewFilterTypePartial()
	// a selector of another function selects every item
	foreign := &model.FilterType{MeasurementListDataSelectors: &model.MeasurementListDataSelectorsType{
		MeasurementId: util.Ptr(model.MeasurementIdType(1)),
	}}

	type write struct {
		cmd          model.CmdType
		partial, del *model.FilterType
	}

	for name, get := range map[string]func(s *csWriteSetup) write{
		"another key selected": func(s *csWriteSetup) write {
			return write{configs(config(unknownKey, 1)), selectKey(s.failsafeConsumption), nil}
		},
		"key selected, entry for the other failsafe limit": func(s *csWriteSetup) write {
			return write{configs(config(s.failsafeProduction, 1)), selectKey(s.failsafeConsumption), nil}
		},
		"key selected, several entries": func(s *csWriteSetup) write {
			return write{configs(config(s.failsafeConsumption, 1), config(s.failsafeProduction, 1)), selectKey(s.failsafeConsumption), nil}
		},
		"every key selected": func(*csWriteSetup) write {
			return write{configs(config(unknownKey, 1)), selectKey(nil), nil}
		},
		"key selected by another function": func(*csWriteSetup) write {
			return write{configs(config(unknownKey, 1)), foreign, nil}
		},
		"key deleted": func(s *csWriteSetup) write {
			return write{configs(model.DeviceConfigurationKeyValueDataType{KeyId: unknownKey}), partial, selectKey(s.failsafeConsumption)}
		},
		"value deleted": func(s *csWriteSetup) write {
			return write{configs(model.DeviceConfigurationKeyValueDataType{KeyId: unknownKey}), partial, deleteValue(s.failsafeConsumption)}
		},
		"value deleted, entry without a value": func(s *csWriteSetup) write {
			return write{configs(model.DeviceConfigurationKeyValueDataType{KeyId: s.failsafeConsumption}), partial, deleteValue(s.failsafeConsumption)}
		},
		"value deleted, entry for the other failsafe limit": func(s *csWriteSetup) write {
			return write{configs(config(s.failsafeProduction, 1)), partial, deleteValue(s.failsafeConsumption)}
		},
		"key written twice": func(s *csWriteSetup) write {
			return write{configs(config(s.failsafeConsumption, 1), config(s.failsafeConsumption, 2)), partial, nil}
		},

		"limit selected, entry without id": func(s *csWriteSetup) write {
			return write{limits(limit(nil, 1)), selectLimit(s.consumptionLimit), nil}
		},
		"another limit selected": func(s *csWriteSetup) write {
			return write{limits(limit(unknownLimit, 1)), selectLimit(s.consumptionLimit), nil}
		},
		"limit selected by another function": func(*csWriteSetup) write {
			return write{limits(limit(unknownLimit, 1)), foreign, nil}
		},
		"entry for all limits": func(*csWriteSetup) write {
			return write{limits(limit(nil, 1)), partial, nil}
		},
		"list without ids": func(*csWriteSetup) write {
			return write{limits(limit(nil, 1)), nil, nil}
		},
		"limit deleted": func(s *csWriteSetup) write {
			return write{limits(model.LoadControlLimitDataType{LimitId: unknownLimit}), partial, selectLimit(s.consumptionLimit)}
		},
		"limit value deleted": func(s *csWriteSetup) write {
			return write{limits(limit(s.consumptionLimit, 1)), partial, deleteLimit(s.consumptionLimit,
				&model.LoadControlLimitDataElementsType{Value: &model.ScaledNumberElementsType{}, TimePeriod: period.TimePeriod})}
		},
		"time period of the other limit deleted": func(s *csWriteSetup) write {
			return write{limits(limit(s.consumptionLimit, 1)), partial, deleteLimit(s.productionLimit, period)}
		},
		"limit written twice": func(s *csWriteSetup) write {
			return write{limits(limit(s.consumptionLimit, 1), limit(s.consumptionLimit, 2)), partial, nil}
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newCSWriteSetup(t)
			w := get(s)

			feature, function := s.localFeature, model.FunctionTypeDeviceConfigurationKeyValueListData
			if w.cmd.LoadControlLimitListData != nil {
				feature, function = s.loadControl, model.FunctionTypeLoadControlLimitListData
			}
			before := stored(t, feature, function)

			s.write(t, feature, 7, w.cmd, w.partial, w.del)
			s.approve(7)

			assert.Equal(t, before, stored(t, feature, function))
		})
	}

	// what the entries do state is still applied after the approval
	t.Run("supported", func(t *testing.T) {
		s := newCSWriteSetup(t)
		failsafe := func() float64 {
			value, _, err := s.lpc.FailsafeConsumptionActivePowerLimit()
			require.NoError(t, err)
			return value
		}

		s.write(t, s.localFeature, 1, configs(config(s.failsafeConsumption, 1000)), selectKey(s.failsafeConsumption), nil)
		assert.Equal(t, 0.0, failsafe())
		s.approve(1)
		assert.Equal(t, 1000.0, failsafe())

		s.write(t, s.localFeature, 2, configs(config(s.failsafeConsumption, 2000)), partial, deleteValue(s.failsafeConsumption))
		assert.Equal(t, 1000.0, failsafe())
		s.approve(2)
		assert.Equal(t, 2000.0, failsafe())

		// not for the use cases
		s.write(t, s.localFeature, 3, configs(model.DeviceConfigurationKeyValueDataType{KeyId: unknownKey}), partial, deleteValue(unknownKey))
		assert.Empty(t, s.lpc.PendingDeviceConfigurations())
		assert.Equal(t, 2000.0, failsafe())

		entry := limit(s.consumptionLimit, 3000)
		entry.TimePeriod = model.NewTimePeriodTypeWithRelativeEndTime(time.Hour)
		s.write(t, s.loadControl, 4, limits(entry), selectLimit(s.consumptionLimit), nil)
		s.approve(4)
		value, err := s.lpc.ConsumptionLimit()
		assert.NoError(t, err)
		assert.Equal(t, 3000.0, value.Value)
		assert.Equal(t, time.Hour, value.Duration)

		s.write(t, s.loadControl, 5, limits(limit(s.consumptionLimit, 4000)), partial, deleteLimit(s.consumptionLimit, period))
		s.approve(5)
		value, err = s.lpc.ConsumptionLimit()
		assert.NoError(t, err)
		assert.Equal(t, 4000.0, value.Value)
		assert.Equal(t, time.Duration(0), value.Duration)

		// both limits, without a period each
		s.write(t, s.loadControl, 6, limits(limit(s.consumptionLimit, 5000), limit(s.productionLimit, -5000)), partial, deleteLimit(nil, period))
		s.approve(6)
		value, err = s.lpp.ProductionLimit()
		assert.NoError(t, err)
		assert.Equal(t, -5000.0, value.Value)
	})
}
