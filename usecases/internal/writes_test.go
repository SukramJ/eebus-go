package internal

import (
	"testing"
	"time"

	spineapi "github.com/enbility/spine-go/api"
	spinemocks "github.com/enbility/spine-go/mocks"
	"github.com/enbility/spine-go/model"
	"github.com/enbility/spine-go/util"
	"github.com/stretchr/testify/assert"
)

func TestApprovedWrites(t *testing.T) {
	write := func(device spineapi.DeviceRemoteInterface, counter model.MsgCounterType) *spineapi.Message {
		return &spineapi.Message{DeviceRemote: device, RequestHeader: &model.HeaderType{MsgCounter: util.Ptr(counter)}}
	}
	first, second := spinemocks.NewDeviceRemoteInterface(t), spinemocks.NewDeviceRemoteInterface(t)
	start := time.Now()

	var sut ApprovedWrites
	assert.True(t, sut.addAt(write(first, 1), start))
	assert.False(t, sut.addAt(write(first, 1), start.Add(time.Second)))
	assert.True(t, sut.addAt(write(first, 2), start.Add(time.Second)))
	assert.True(t, sut.addAt(write(second, 1), start.Add(time.Second)))
	assert.Len(t, sut.known, 3)

	// old writes are forgotten
	assert.True(t, sut.addAt(write(first, 1), start.Add(approvedWriteRetention+time.Millisecond)))
	assert.False(t, sut.addAt(write(first, 2), start.Add(approvedWriteRetention+time.Millisecond)))
	assert.True(t, sut.addAt(write(second, 3), start.Add(3*approvedWriteRetention)))
	assert.Len(t, sut.known, 1)
	assert.Len(t, sut.order, 1)
}
