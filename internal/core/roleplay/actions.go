package roleplay

import (
	"fmt"
	"slices"
	"strings"

	"frthink/internal/core/models"
)

// ActionType enumerates all 18 roleplay action types defined by Android v0.8.405.
type ActionType string

// All 18 Android v0.8.405 roleplay action types.
const (
	ActionStart        ActionType = "START"
	ActionSpeak        ActionType = "SPEAK"
	ActionGroupChat    ActionType = "GROUP_CHAT"
	ActionMessage      ActionType = "MESSAGE"
	ActionPhoneRead    ActionType = "PHONE_READ"
	ActionContact      ActionType = "CONTACT"
	ActionMove         ActionType = "MOVE"
	ActionTime         ActionType = "TIME"
	ActionAction       ActionType = "ACTION"
	ActionObserve      ActionType = "OBSERVE"
	ActionStealth      ActionType = "STEALTH"
	ActionManualAdjust ActionType = "MANUAL_ADJUST"
	ActionPosition     ActionType = "POSITION"
	ActionNPCEvent     ActionType = "NPC_EVENT"
	ActionPlay         ActionType = "PLAY"
	ActionReplay       ActionType = "REPLAY"
	ActionVariant      ActionType = "VARIANT"
	ActionLegacy       ActionType = "LEGACY"
)

var allActions = []ActionType{
	ActionStart, ActionSpeak, ActionGroupChat, ActionMessage,
	ActionPhoneRead, ActionContact, ActionMove, ActionTime,
	ActionAction, ActionObserve, ActionStealth, ActionManualAdjust,
	ActionPosition, ActionNPCEvent, ActionPlay, ActionReplay,
	ActionVariant, ActionLegacy,
}

var actionLabels = map[ActionType]string{
	ActionStart:        "开始",
	ActionSpeak:        "发言",
	ActionGroupChat:    "群聊",
	ActionMessage:      "消息",
	ActionPhoneRead:    "已读",
	ActionContact:      "联系人",
	ActionMove:         "移动",
	ActionTime:         "时间",
	ActionAction:       "行动",
	ActionObserve:      "观察",
	ActionStealth:      "隐蔽",
	ActionManualAdjust: "人工调整",
	ActionPosition:     "站位",
	ActionNPCEvent:     "NPC事件",
	ActionPlay:         "自由演绎",
	ActionReplay:       "重新演绎",
	ActionVariant:      "切换版本",
	ActionLegacy:       "旧档",
}

// AllActions returns all 18 action types in spec order.
func AllActions() []ActionType {
	return slices.Clone(allActions)
}

// Label returns the Simplified Chinese display label for the action type.
func (a ActionType) Label() string {
	if label, ok := actionLabels[a]; ok {
		return label
	}
	return string(a)
}

// ReplaySafe reports whether the action defaults to replaySafe=true per spec §2.1.
func (a ActionType) ReplaySafe() bool {
	switch a {
	case ActionPhoneRead, ActionContact, ActionStealth, ActionManualAdjust, ActionPosition, ActionVariant:
		return true
	default:
		return false
	}
}

// ActionFromEntryCode maps external/UI entry codes to ActionType per spec §2.2.
func ActionFromEntryCode(code string) ActionType {
	switch strings.ToLower(strings.TrimSpace(code)) {
	case "start":
		return ActionStart
	case "talk", "speak":
		return ActionSpeak
	case "group_chat", "group":
		return ActionGroupChat
	case "message", "phone_message":
		return ActionMessage
	case "phone_read", "moment", "moments":
		return ActionPhoneRead
	case "contact":
		return ActionContact
	case "route_move", "move", "transition", "resume-transition":
		return ActionMove
	case "time", "transition_time", "advance_time":
		return ActionTime
	case "act", "action":
		return ActionAction
	case "observe":
		return ActionObserve
	case "stealth", "hide":
		return ActionStealth
	case "manual_adjust":
		return ActionManualAdjust
	case "position":
		return ActionPosition
	case "npc_event":
		return ActionNPCEvent
	case "play":
		return ActionPlay
	case "reroll", "replay":
		return ActionReplay
	case "variant":
		return ActionVariant
	case "legacy":
		return ActionLegacy
	default:
		return ActionObserve
	}
}

// ActionFromActID splits "act" entry IDs into STEALTH vs ACTION per spec §2.2.
func ActionFromActID(actionID string) ActionType {
	trimmed := strings.TrimSpace(actionID)
	if trimmed == "hide:leave" {
		return ActionStealth
	}
	if rest, ok := strings.CutPrefix(trimmed, "hide:enter:"); ok && strings.TrimSpace(rest) != "" {
		return ActionStealth
	}
	return ActionAction
}

// DaySlot represents one of the four daily time slots in Android v0.8.405.
type DaySlot string

// The four daily time slots in chronological order.
const (
	SlotMorning   DaySlot = "MORNING"
	SlotAfternoon DaySlot = "AFTERNOON"
	SlotEvening   DaySlot = "EVENING"
	SlotNight     DaySlot = "NIGHT"
)

var slotOrder = []DaySlot{SlotMorning, SlotAfternoon, SlotEvening, SlotNight}

var slotLabels = map[DaySlot]string{
	SlotMorning:   "上午",
	SlotAfternoon: "下午",
	SlotEvening:   "傍晚",
	SlotNight:     "深夜",
}

// Label returns the Chinese display label for the slot.
func (s DaySlot) Label() string {
	if label, ok := slotLabels[s]; ok {
		return label
	}
	return "上午"
}

func slotIndex(s DaySlot) int {
	for i, candidate := range slotOrder {
		if candidate == s {
			return i
		}
	}
	return 0
}

// ParseDaySlot converts canonical names or Chinese/English aliases to a DaySlot.
func ParseDaySlot(raw string) (DaySlot, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "morning", "上午", "清晨", "早上", "早晨":
		return SlotMorning, true
	case "afternoon", "下午", "中午":
		return SlotAfternoon, true
	case "evening", "傍晚", "晚上":
		return SlotEvening, true
	case "night", "深夜", "凌晨", "夜里", "夜晚":
		return SlotNight, true
	default:
		return "", false
	}
}

// Label returns the formatted Chinese clock label, e.g. "第1年4月1日 上午".
func (c WorldClock) Label() string {
	year := max(c.Year, 1)
	month := max(c.Month, 1)
	day := max(c.Day, 1)
	return fmt.Sprintf("第%d年%d月%d日 %s", year, month, day, c.Slot.Label())
}

// AdvanceClock advances a WorldClock forward by the given number of slots.
// Zero or negative slots return the normalized clock unchanged (monotonic).
func AdvanceClock(clock WorldClock, slots int) WorldClock {
	out := clock
	if out.Year <= 0 {
		out.Year = 1
	}
	if out.Month <= 0 {
		out.Month = 4
	}
	if out.Day <= 0 {
		out.Day = 1
	}
	if out.Slot == "" {
		out.Slot = SlotMorning
	}
	if slots <= 0 {
		return out
	}
	total := slotIndex(out.Slot) + slots
	addDays := total / len(slotOrder)
	out.Slot = slotOrder[total%len(slotOrder)]
	out.Day += addDays
	for out.Day > 30 {
		out.Day -= 30
		out.Month++
		if out.Month > 12 {
			out.Month = 1
			out.Year++
		}
	}
	return out
}

// CompareClock returns -1 if a < b, 0 if equal, and +1 if a > b.
func CompareClock(a, b WorldClock) int {
	aKey := [4]int{max(a.Year, 1), max(a.Month, 1), max(a.Day, 1), slotIndex(a.Slot)}
	bKey := [4]int{max(b.Year, 1), max(b.Month, 1), max(b.Day, 1), slotIndex(b.Slot)}
	for i := range 4 {
		if aKey[i] < bKey[i] {
			return -1
		}
		if aKey[i] > bKey[i] {
			return 1
		}
	}
	return 0
}

// RouteCost computes the slot cost to travel from fromID to toID.
// Same area or direct parent-child transitions cost 0 slots (instant);
// explicit routes use their CostSlots; default cross-area moves cost 1 slot.
func RouteCost(world World, fromID, toID string) int {
	from := strings.TrimSpace(fromID)
	to := strings.TrimSpace(toID)
	if from == "" || to == "" || from == to {
		return 0
	}
	for _, r := range world.Routes {
		if (r.FromID == from && r.ToID == to) || (r.FromID == to && r.ToID == from) {
			return max(r.CostSlots, 0)
		}
	}
	if AreLocationsAdjacentHierarchy(world.Locations, from, to) {
		return 0
	}
	return 1
}

// AreLocationsAdjacentHierarchy reports whether two locations share the same parent
// or have a direct parent-child relationship.
func AreLocationsAdjacentHierarchy(locations []Location, aID, bID string) bool {
	if aID == bID {
		return true
	}
	a, okA := findLocation(locations, aID)
	b, okB := findLocation(locations, bID)
	if !okA || !okB {
		return false
	}
	if a.ParentID != "" && a.ParentID == b.ID {
		return true
	}
	if b.ParentID != "" && b.ParentID == a.ID {
		return true
	}
	return a.ParentID != "" && a.ParentID == b.ParentID
}

func findLocation(locations []Location, id string) (Location, bool) {
	for _, loc := range locations {
		if loc.ID == id {
			return loc, true
		}
	}
	return Location{}, false
}

// NPCIntentKinds lists the 14 allowed selfState.intentKind values from spec §3.6.
var NPCIntentKinds = []string{
	"APPROACH", "CONFIDE", "INVITE", "QUESTION", "APOLOGIZE",
	"AVOID", "HELP", "WARN", "RECONCILE", "DELIVER",
	"OBSERVE", "REJECT", "REQUEST", "CONTACT",
}

// IntentTagWhitelist lists the 25 canonical Chinese intent tags from spec §3.7.
var IntentTagWhitelist = []string{
	"试探", "隐瞒", "回避", "示好", "求助",
	"警告", "日常", "约见", "追问", "回应",
	"插话", "联络", "观察", "调查", "交易",
	"拒绝", "道歉", "邀请", "告别", "安慰",
	"提醒", "解释", "确认", "请求", "协商",
}

// BootstrapWorldFromBook initializes a usable default roleplay World from an existing
// book's title, characters, and setting if no roleplay world has been configured yet.
func BootstrapWorldFromBook(bookTitle string, world models.WorldBook) World {
	const defaultLocID = "loc:main"
	locName := strings.TrimSpace(bookTitle)
	if locName == "" {
		locName = "主场景"
	}

	w := World{
		Enabled:          true,
		StartLocationID:  defaultLocID,
		PlayerLocationID: defaultLocID,
		GlobalRules:      strings.TrimSpace(world.Setting),
		Clock: WorldClock{
			Year:  1,
			Month: 4,
			Day:   1,
			Slot:  SlotMorning,
		},
		Locations: []Location{
			{
				ID:   defaultLocID,
				Name: locName,
			},
		},
		Routes:          []Route{},
		CharacterStates: map[string]CharacterState{},
		Facts:           []WorldFact{},
		Relationships: RelationshipGraph{
			Dimensions: []RelationshipDimension{
				{ID: "affection", Name: "好感", Initial: 0, Min: -100, Max: 100, MaxStep: 10},
				{ID: "trust", Name: "信任", Initial: 0, Min: -100, Max: 100, MaxStep: 10},
			},
			Edges: []RelationshipEdge{},
		},
		Numbers:           []SceneNumber{},
		Variables:         []SceneVariable{},
		GlobalActions:     []SceneAction{},
		PresetEvents:      []SceneEvent{},
		Mailbox:           []PhoneMessage{},
		Moments:           []MomentPost{},
		BackgroundRecords: []BackgroundRecord{},
	}

	for _, card := range world.Characters {
		if !card.IsEnabled() {
			continue
		}
		locID := defaultLocID
		activity := ""
		for _, slot := range card.Schedule {
			if ds, ok := ParseDaySlot(slot.Slot); ok && ds == SlotMorning {
				if strings.TrimSpace(slot.LocationID) != "" {
					locID = strings.TrimSpace(slot.LocationID)
					if _, exists := findLocation(w.Locations, locID); !exists {
						w.Locations = append(w.Locations, Location{ID: locID, Name: locID})
					}
				}
				activity = strings.TrimSpace(slot.Activity)
				break
			}
		}
		w.CharacterStates[card.ID] = CharacterState{
			LocationID:    locID,
			CurrentIntent: strings.TrimSpace(card.InitialIntent),
			DailyActivity: activity,
		}
	}

	for _, ev := range world.Events {
		w.PresetEvents = append(w.PresetEvents, SceneEvent{
			ID:         "evt:" + ev.ID,
			Label:      ev.Title,
			Summary:    ev.Development,
			LocationID: defaultLocID,
			Public:     false,
		})
	}
	w.Normalize()
	return w
}

// VisibleEvents returns unresolved events visible from observerLocationID at the current clock slot.
func VisibleEvents(world World, observerLocationID string) []SceneEvent {
	var out []SceneEvent
	for _, ev := range world.PresetEvents {
		if ev.ID == "" || slices.Contains(world.ResolvedEventIDs, ev.ID) {
			continue
		}
		if len(ev.Slots) > 0 && !slices.Contains(ev.Slots, world.Clock.Slot) {
			continue
		}
		if !requiresMatch(world, ev.Requires) {
			continue
		}
		if ev.LocationID == observerLocationID || (ev.Public && AreLocationsAdjacentHierarchy(world.Locations, ev.LocationID, observerLocationID)) {
			out = append(out, ev)
		}
	}
	return out
}

func requiresMatch(world World, requires map[string]string) bool {
	for k, want := range requires {
		found := false
		for _, v := range world.Variables {
			if v.ID == k {
				if v.Value != want {
					return false
				}
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
