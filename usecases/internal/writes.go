package internal

import (
	"errors"
	"reflect"
	"sync"
	"time"

	spineapi "github.com/enbility/spine-go/api"
	"github.com/enbility/spine-go/model"
)

// ErrWriteFormNotSupported is returned for a write that changes data of the use
// case in a way its entries do not state, so the application can not decide on it
var ErrWriteFormNotSupported = errors.New("combination of filters and entries not supported")

// approvedWriteRetention is how long an approved write is remembered. It has to
// be longer than a write can wait for its approvals: spine-go drops it after
// 10 seconds, if the application did not set another timeout.
const approvedWriteRetention = time.Minute

type writeKey struct {
	device  spineapi.DeviceRemoteInterface
	counter model.MsgCounterType
}

// ApprovedWrites remembers the writes a use case approved on its own, because
// they do not contain its data. spine-go counts the approvals by message counter,
// so another write with the same counter must not be approved as well.
//
// The zero value is ready to use.
type ApprovedWrites struct {
	mux   sync.Mutex
	known map[writeKey]struct{}
	order []approvedWrite // the oldest first
}

type approvedWrite struct {
	key writeKey
	at  time.Time
}

// Add remembers the write and returns false if the device already sent
// another one with the same message counter
func (a *ApprovedWrites) Add(msg *spineapi.Message) bool {
	return a.addAt(msg, time.Now())
}

func (a *ApprovedWrites) addAt(msg *spineapi.Message, now time.Time) bool {
	key := writeKey{device: msg.DeviceRemote, counter: *msg.RequestHeader.MsgCounter}

	a.mux.Lock()
	defer a.mux.Unlock()

	for len(a.order) > 0 && now.Sub(a.order[0].at) > approvedWriteRetention {
		delete(a.known, a.order[0].key)
		a.order = a.order[1:]
	}

	if _, exists := a.known[key]; exists {
		return false
	}

	if a.known == nil {
		a.known = make(map[writeKey]struct{})
	}
	a.known[key] = struct{}{}
	a.order = append(a.order, approvedWrite{key: key, at: now})

	return true
}

// LimitWriteRequiresApproval checks if an incoming load control limit write
// changes the limit with the given id
//
// Returns ErrWriteFormNotSupported if it does so in a way the entry for the limit does not state
func LimitWriteRequiresApproval(msg *spineapi.Message, limitId model.LoadControlLimitIdType) (bool, error) {
	var entries []writeEntry[model.LoadControlLimitIdType]
	for _, item := range msg.Cmd.LoadControlLimitListData.LoadControlLimitData {
		entries = append(entries, writeEntry[model.LoadControlLimitIdType]{id: item.LimitId})
	}

	return writeRequiresApproval(msg, writeForm[model.LoadControlLimitIdType]{
		function: model.FunctionTypeLoadControlLimitListData,
		entries:  entries,
		ids:      []model.LoadControlLimitIdType{limitId},
		item: func(id model.LoadControlLimitIdType) any {
			return &model.LoadControlLimitDataType{LimitId: &id}
		},
		selectorId: func(selector any) *model.LoadControlLimitIdType {
			if s, ok := selector.(*model.LoadControlLimitListDataSelectorsType); ok {
				return s.LimitId
			}
			return nil
		},
		// deleting the time period makes the limit valid until further notice
		mayDelete: func(elements any, _ writeEntry[model.LoadControlLimitIdType]) bool {
			e, ok := elements.(*model.LoadControlLimitDataElementsType)
			return ok && namesOnly(e, "TimePeriod")
		},
	})
}

// writeEntry is an entry of a written list
type writeEntry[K comparable] struct {
	id       *K
	hasValue bool
}

// writeForm describes a list write for writeRequiresApproval
type writeForm[K comparable] struct {
	function   model.FunctionType
	entries    []writeEntry[K]
	ids        []K                                          // the ids the use case is responsible for
	item       func(id K) any                               // a list item with this id
	selectorId func(selector any) *K                        // the id a selector names, if it does
	mayDelete  func(elements any, entry writeEntry[K]) bool // may the elements be deleted next to this entry
}

// check if a write changes one of the ids the use case is responsible for
//
// The filters are read the same way spine-go does when it applies the write, see
// UpdateList in its model package. The application is only told about the entries,
// therefore everything the write does to an id has to be stated by the one entry for it.
func writeRequiresApproval[K comparable](msg *spineapi.Message, form writeForm[K]) (bool, error) {
	own := make(map[K][]writeEntry[K], len(form.ids))
	for _, id := range form.ids {
		own[id] = nil
	}

	required := false
	unnamed := false
	for _, entry := range form.entries {
		if entry.id == nil {
			unnamed = true
			continue
		}
		if _, exists := own[*entry.id]; !exists {
			continue
		}
		own[*entry.id] = append(own[*entry.id], entry)
		required = true
	}

	for _, entries := range own {
		if len(entries) > 1 {
			return false, ErrWriteFormNotSupported
		}
	}

	if deletes := filterData(msg.FilterDelete, form.function); deletes != nil &&
		(deletes.Selector != nil || deletes.Elements != nil) {
		for id, entries := range own {
			if deletes.Selector != nil && !deletes.SelectorMatch(form.item(id)) {
				continue
			}
			if len(entries) != 1 || deletes.Elements == nil || !form.mayDelete(deletes.Elements, entries[0]) {
				return false, ErrWriteFormNotSupported
			}
		}
	}

	if partial := filterData(msg.FilterPartial, form.function); partial != nil && partial.Selector != nil {
		selected := required
		for id := range own {
			selected = selected || partial.SelectorMatch(form.item(id))
		}
		if !selected || len(form.entries) == 0 {
			return false, nil
		}

		// the first entry is copied to the selected item, together with its id
		id := form.selectorId(partial.Selector)
		if id == nil || len(form.entries) != 1 || unnamed || *form.entries[0].id != *id {
			return false, ErrWriteFormNotSupported
		}
		return true, nil
	}

	// an entry without an id is written to every item or replaces the list
	if unnamed {
		return false, ErrWriteFormNotSupported
	}

	return required, nil
}

// return what a filter contains or nil if there is none
func filterData(filter *model.FilterType, function model.FunctionType) *model.FilterData {
	if filter == nil {
		return nil
	}

	data, err := filter.Data(&function)
	if err != nil {
		return nil
	}

	return data
}

// check if the element with the given name is the only one set
func namesOnly[T any](elements *T, name string) bool {
	v := reflect.ValueOf(elements).Elem()
	for i := range v.NumField() {
		if v.Field(i).IsNil() == (v.Type().Field(i).Name == name) {
			return false
		}
	}

	return true
}
