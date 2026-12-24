package core

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

const (
	MinPanelSlots    = 1
	MaxPanelSlotsCap = 9
)

// PanelSlotKind classifies what a top-bar panel slot renders.
type PanelSlotKind string

const (
	SlotKindFlow    PanelSlotKind = "flow"
	SlotKindLibrary PanelSlotKind = "library"
)

// InputSourceKind describes where a panel slot reads its input from and
// whether it shares a buffer with other slots or stays isolated.
type InputSourceKind string

const (
	InputShared     InputSourceKind = "shared"
	InputIsolated   InputSourceKind = "isolated"
	InputSelection  InputSourceKind = "selection"
	InputClipboard  InputSourceKind = "clipboard"
	InputScreenshot InputSourceKind = "screenshot"
	InputSlotOutput InputSourceKind = "slot_output"
	InputSlotInput  InputSourceKind = "slot_input"
)

// AllInputSourceKinds lists every supported input source kind in UI display order.
var AllInputSourceKinds = []InputSourceKind{
	InputShared,
	InputIsolated,
	InputSelection,
	InputClipboard,
	InputScreenshot,
	InputSlotOutput,
	InputSlotInput,
}

// SlotInputSource configures where a panel slot receives its input.
type SlotInputSource struct {
	Kind       InputSourceKind `json:"kind"`
	FromSlotID string          `json:"fromSlotID,omitempty"`
}

// PanelSlot describes one configurable functional tab in the central panel's
// top bar.
type PanelSlot struct {
	ID           string          `json:"id"`
	Name         string          `json:"name,omitempty"`
	Kind         PanelSlotKind   `json:"kind"`
	FlowID       string          `json:"flowID,omitempty"`
	InputSource  SlotInputSource `json:"inputSource"`
	AllowOCRSwap bool            `json:"allowOCRSwap,omitempty"`
}

// DefaultPanelSlots returns the 4 familiar out-of-the-box top-bar slots, all
// backed by the unified Flow/Slot model with screenshot input isolated.
func DefaultPanelSlots() []PanelSlot {
	return []PanelSlot{
		{
			ID:          "slot.translate",
			Kind:        SlotKindFlow,
			FlowID:      "builtin.translate",
			InputSource: SlotInputSource{Kind: InputShared},
		},
		{
			ID:          "slot.rewrite",
			Kind:        SlotKindFlow,
			FlowID:      "builtin.rewrite",
			InputSource: SlotInputSource{Kind: InputShared},
		},
		{
			ID:           "slot.ocr",
			Kind:         SlotKindFlow,
			FlowID:       "builtin.ocr_translate",
			InputSource:  SlotInputSource{Kind: InputScreenshot},
			AllowOCRSwap: true,
		},
		{
			ID:          "slot.flows",
			Kind:        SlotKindLibrary,
			InputSource: SlotInputSource{Kind: InputShared},
		},
	}
}

func copyPanelSlots(in []PanelSlot) []PanelSlot {
	if in == nil {
		return nil
	}
	out := make([]PanelSlot, len(in))
	copy(out, in)
	return out
}

// InsertPinnedPanelSlot inserts slot right before the first SlotKindLibrary
// ("流水线") catch-all slot so the library tab stays at the trailing end of
// the top bar. When no library slot exists, slot is appended at the end.
// Returns the resulting slice copy and the inserted index.
func InsertPinnedPanelSlot(slots []PanelSlot, slot PanelSlot) ([]PanelSlot, int) {
	out := copyPanelSlots(slots)
	if idx := slices.IndexFunc(out, func(sl PanelSlot) bool { return sl.Kind == SlotKindLibrary }); idx >= 0 {
		out = slices.Insert(out, idx, slot)
		return out, idx
	}
	out = append(out, slot)
	return out, len(out) - 1
}

// ValidInputSourceKind reports whether k is one of the known input sources.
func ValidInputSourceKind(k InputSourceKind) bool {
	return slices.Contains(AllInputSourceKinds, k)
}

func validPanelSlotKind(k PanelSlotKind) bool {
	return k == SlotKindFlow || k == SlotKindLibrary
}

func flowByIDSlice(flows []Flow, id string) (Flow, bool) {
	if i := slices.IndexFunc(flows, func(f Flow) bool { return f.ID == id }); i >= 0 {
		return flows[i], true
	}
	return Flow{}, false
}

func hasSlotInputCycle(slots []PanelSlot) bool {
	byID := make(map[string]PanelSlot, len(slots))
	for _, sl := range slots {
		byID[sl.ID] = sl
	}
	// 0 = unvisited, 1 = visiting, 2 = visited
	state := make(map[string]int, len(slots))
	var visit func(id string) bool
	visit = func(id string) bool {
		switch state[id] {
		case 1:
			return true
		case 2:
			return false
		}
		state[id] = 1
		sl, ok := byID[id]
		if ok && sl.InputSource.Kind == InputSlotInput && sl.InputSource.FromSlotID != "" {
			if visit(sl.InputSource.FromSlotID) {
				return true
			}
		}
		state[id] = 2
		return false
	}
	for _, sl := range slots {
		if visit(sl.ID) {
			return true
		}
	}
	return false
}

// ValidatePanelSlots validates a user-configured panel slot list (1..9).
func ValidatePanelSlots(slots []PanelSlot, allFlows []Flow) error {
	if len(slots) < MinPanelSlots {
		return errors.New("至少需要保留 1 个面板功能区")
	}
	if len(slots) > MaxPanelSlotsCap {
		return fmt.Errorf("功能区数量（%d）不能超过上限（%d）", len(slots), MaxPanelSlotsCap)
	}
	seenIDs := make(map[string]bool, len(slots))
	for i, sl := range slots {
		id := strings.TrimSpace(sl.ID)
		if id == "" {
			return fmt.Errorf("第 %d 个功能区缺少 ID", i+1)
		}
		if seenIDs[id] {
			return fmt.Errorf("功能区 ID %q 重复", id)
		}
		seenIDs[id] = true
		if !validPanelSlotKind(sl.Kind) {
			return fmt.Errorf("功能区 %q 类型无效", id)
		}
		if sl.Kind == SlotKindFlow {
			if _, ok := flowByIDSlice(allFlows, strings.TrimSpace(sl.FlowID)); !ok {
				return fmt.Errorf("功能区 %q 绑定的流水线 %q 不存在", id, sl.FlowID)
			}
		}
		if !ValidInputSourceKind(sl.InputSource.Kind) {
			return fmt.Errorf("功能区 %q 的输入来源无效", id)
		}
	}
	for _, sl := range slots {
		if sl.InputSource.Kind == InputSlotOutput || sl.InputSource.Kind == InputSlotInput {
			from := strings.TrimSpace(sl.InputSource.FromSlotID)
			if from == "" {
				return fmt.Errorf("功能区 %q 需要指定来源功能区", sl.ID)
			}
			if from == sl.ID {
				return fmt.Errorf("功能区 %q 不能引用自身作为输入来源", sl.ID)
			}
			if !seenIDs[from] {
				return fmt.Errorf("功能区 %q 引用的来源功能区 %q 不存在", sl.ID, from)
			}
		}
	}
	if hasSlotInputCycle(slots) {
		return errors.New("功能区原文引用存在循环依赖")
	}
	return nil
}

func sanitizePanelSlots(slots []PanelSlot, ocrFlowID string, allFlows []Flow) []PanelSlot {
	if len(slots) == 0 {
		slots = DefaultPanelSlots()
		if ocrFlowID != "" {
			for i := range slots {
				if slots[i].ID == "slot.ocr" {
					slots[i].FlowID = ocrFlowID
				}
			}
		}
	} else {
		slots = copyPanelSlots(slots)
	}
	if len(slots) > MaxPanelSlotsCap {
		slots = slots[:MaxPanelSlotsCap]
	}

	seen := make(map[string]bool, len(slots))
	nextID := 1
	for i := range slots {
		sl := &slots[i]
		sl.ID = strings.TrimSpace(sl.ID)
		if sl.ID == "" || seen[sl.ID] {
			for {
				cand := "slot.custom_" + strconv.Itoa(nextID)
				nextID++
				if !seen[cand] {
					sl.ID = cand
					break
				}
			}
		}
		seen[sl.ID] = true
		sl.Name = strings.TrimSpace(sl.Name)
		if !validPanelSlotKind(sl.Kind) {
			sl.Kind = SlotKindFlow
		}
		// Keep default slot.ocr aligned when a legacy/test config only updated OCRFlowID.
		if sl.ID == "slot.ocr" && sl.AllowOCRSwap && ocrFlowID != "" && sl.FlowID == "builtin.ocr_translate" && ocrFlowID != "builtin.ocr_translate" {
			sl.FlowID = ocrFlowID
		}
		if sl.Kind == SlotKindFlow {
			sl.FlowID = strings.TrimSpace(sl.FlowID)
			f, ok := flowByIDSlice(allFlows, sl.FlowID)
			if !ok {
				if sl.InputSource.Kind == InputScreenshot {
					sl.FlowID = "builtin.ocr_translate"
				} else {
					sl.FlowID = "builtin.translate"
				}
				f, _ = flowByIDSlice(allFlows, sl.FlowID)
			}
			if !ValidInputSourceKind(sl.InputSource.Kind) {
				if FlowIsImageInput(f) {
					sl.InputSource.Kind = InputScreenshot
				} else {
					sl.InputSource.Kind = InputShared
				}
			}
		} else {
			sl.FlowID = ""
			sl.AllowOCRSwap = false
			if !ValidInputSourceKind(sl.InputSource.Kind) {
				sl.InputSource.Kind = InputShared
			}
		}
		sl.InputSource.FromSlotID = strings.TrimSpace(sl.InputSource.FromSlotID)
		if sl.InputSource.Kind != InputSlotOutput && sl.InputSource.Kind != InputSlotInput {
			sl.InputSource.FromSlotID = ""
		}
		if !SlotSupportsOCRSwap(*sl, allFlows) {
			sl.AllowOCRSwap = false
		}
	}

	// Second pass: heal dangling or self-referencing FromSlotID.
	for i := range slots {
		sl := &slots[i]
		if sl.InputSource.Kind == InputSlotOutput || sl.InputSource.Kind == InputSlotInput {
			if sl.InputSource.FromSlotID == "" || sl.InputSource.FromSlotID == sl.ID || !seen[sl.InputSource.FromSlotID] {
				sl.InputSource = SlotInputSource{Kind: InputIsolated}
			}
		}
	}
	if hasSlotInputCycle(slots) {
		for i := range slots {
			if slots[i].InputSource.Kind == InputSlotInput {
				slots[i].InputSource = SlotInputSource{Kind: InputIsolated}
			}
		}
	}
	if len(slots) == 0 {
		slots = DefaultPanelSlots()[:1]
	}
	return slots
}

// FlowUsesRuntimeTargetLang reports whether f reads the runtime TargetLang dial
// (either via an unpinned translate step or via a {{target_lang}} template ref).
func FlowUsesRuntimeTargetLang(f Flow) bool {
	found := false
	for _, sg := range f.Stages {
		for _, step := range sg.Steps {
			if step.Block == "translate" && strings.TrimSpace(stringParam(step.Config, "target_lang")) == "" {
				return true
			}
			walkStrings(step.Config, func(s string) {
				if strings.Contains(s, "target_lang") {
					for _, m := range anyRefPattern.FindAllStringSubmatch(s, -1) {
						if len(m) == 2 && m[1] == "target_lang" {
							found = true
						}
					}
				}
			})
			if found {
				return true
			}
		}
	}
	return false
}

// FlowUsesRuntimeRewriteStyle reports whether f has a rewrite step that does
// not pin style_index or instruction, so it follows the panel's rewrite dial.
func FlowUsesRuntimeRewriteStyle(f Flow) bool {
	for _, sg := range f.Stages {
		for _, step := range sg.Steps {
			if step.Block != "rewrite" {
				continue
			}
			_, hasIdx := intParam(step.Config, "style_index")
			hasInstr := strings.TrimSpace(stringParam(step.Config, "instruction")) != ""
			if !hasIdx && !hasInstr {
				return true
			}
		}
	}
	return false
}

// FlowIsImageInput reports whether f starts from a screenshot/image input.
func FlowIsImageInput(f Flow) bool {
	if f.Input == MediaImage {
		return true
	}
	if len(f.Stages) > 0 {
		for _, step := range f.Stages[0].Steps {
			if step.Block == "ocr" {
				return true
			}
		}
	}
	return false
}

// SlotSupportsOCRSwap reports whether sl is an image/screenshot flow slot that
// can host the inline OCR image-pipeline switcher.
func SlotSupportsOCRSwap(sl PanelSlot, allFlows []Flow) bool {
	if sl.Kind != SlotKindFlow {
		return false
	}
	if sl.InputSource.Kind == InputScreenshot {
		return true
	}
	f, ok := flowByIDSlice(allFlows, strings.TrimSpace(sl.FlowID))
	return ok && FlowIsImageInput(f)
}
