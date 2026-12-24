package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	slotPreviewBar = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(8),
		s.Padding(8, 10),
		s.Radius(14),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		cardShadow,
		s.Width(s.Fill),
	)
	slotPreviewStrip = s.Of(
		s.Direction(s.Horizontal),
		s.Align(s.Center),
		s.Gap(6),
		s.Padding(4, 2),
		s.Grow(1),
		s.Width(0),
		s.Overflow(s.ScrollX),
	)
	slotPill = s.Of(
		s.NoShrink(true),
		s.Padding(6, 10),
		s.Radius(10),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Cursor(s.CursorGrab),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	slotPillOn = s.Of(
		slotPill,
		s.Background(s.Palette.Accent.Alpha(0.10)),
		s.BorderColor(s.Palette.Accent),
		s.BorderWidth(1.5),
		pillShadow,
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.14))),
	)
	slotPillDragging = s.Of(
		slotPillOn,
		s.Y(-2),
		s.Scale(1.04),
		s.ZIndex(20),
		s.Cursor(s.CursorGrabbing),
		s.Shadow(s.BoxShadow{Y: 8, Blur: 20, Color: s.RGBA(28, 24, 20, 0.22)}),
	)
	slotPillTransition     = ui.Animate(&ui.Transition{Animation: ui.Snappy, Position: true, Pose: true, Colors: true, Shadow: true})
	slotPillDragTransition = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 90 * time.Millisecond}, Colors: true, Shadow: true})
	slotAddBtn = s.Of(
		s.NoShrink(true),
		s.Width(30),
		s.Height(30),
		s.Radius(15),
		s.Padding(0),
		s.FontSize(16),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	slotInspectorCard = s.Of(
		s.Width(s.Fill),
		s.Padding(16, 18),
		s.Radius(12),
		s.Background(s.Palette.Surface),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		cardShadow,
		s.Gap(12),
	)
	slotIdxBadge = s.Of(
		s.Padding(2, 7),
		s.Radius(6),
		s.Background(s.Palette.Accent),
		s.TextColor(s.Palette.AccentText),
		s.FontSize(11),
		s.FontWeight(s.Semibold),
		s.NoShrink(true),
	)
	slotMoveBtn = s.Of(
		s.Width(28),
		s.Height(26),
		s.Padding(0),
		s.Radius(6),
		s.FontSize(12),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	slotChip = s.Of(
		s.Padding(5, 11),
		s.Radius(999),
		s.FontSize(12),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	slotChipOn = s.Of(
		slotChip,
		s.Background(s.Palette.Accent),
		s.BorderColor(s.Transparent),
		s.TextColor(s.Palette.AccentText),
		pillShadow,
		s.Hover(s.Background(s.Palette.AccentHover)),
	)
	slotChainBox = s.Of(
		s.Width(s.Fill),
		s.Padding(10, 12),
		s.Radius(10),
		s.Background(s.Palette.Accent.Alpha(0.06)),
		s.BorderColor(s.Palette.Accent.Alpha(0.24)),
		s.BorderWidth(1),
		s.Gap(8),
	)
	slotSourcePill = s.Of(
		s.Padding(4, 10),
		s.Radius(8),
		s.FontSize(12),
		s.Background(s.Palette.Background),
		s.BorderColor(s.Palette.Border),
		s.BorderWidth(1),
		s.Hover(s.Background(s.Palette.SurfaceHover)),
	)
	slotSourcePillOn = s.Of(
		slotSourcePill,
		s.Background(s.Palette.Accent.Alpha(0.14)),
		s.BorderColor(s.Palette.Accent),
		s.TextColor(s.Palette.Accent),
		s.Hover(s.Background(s.Palette.Accent.Alpha(0.18))),
	)
)

var (
	commonInputSourceKinds = []core.InputSourceKind{
		core.InputShared,
		core.InputIsolated,
		core.InputScreenshot,
		core.InputClipboard,
		core.InputSelection,
	}
	chainInputSourceKinds = []core.InputSourceKind{
		core.InputSlotOutput,
		core.InputSlotInput,
	}
)

func (st *settingsState) slotByID(id string) (core.PanelSlot, int, bool) {
	for i, sl := range st.panelSlots.Get() {
		if sl.ID == id {
			return sl, i, true
		}
	}
	return core.PanelSlot{}, -1, false
}

func (st *settingsState) slotByIDPeek(id string) (core.PanelSlot, int, bool) {
	for i, sl := range st.panelSlots.Peek() {
		if sl.ID == id {
			return sl, i, true
		}
	}
	return core.PanelSlot{}, -1, false
}

func (st *settingsState) activeSlot() (core.PanelSlot, int, bool) {
	slots := st.panelSlots.Get()
	if len(slots) == 0 {
		return core.PanelSlot{}, -1, false
	}
	id := st.slotSelected.Get()
	for i, sl := range slots {
		if sl.ID == id {
			return sl, i, true
		}
	}
	return slots[0], 0, true
}

func (st *settingsState) selectSlot(id string) {
	sl, _, ok := st.slotByIDPeek(id)
	if !ok {
		slots := st.panelSlots.Peek()
		if len(slots) == 0 {
			st.slotSelected.Set("")
			st.slotLoadedID = ""
			return
		}
		sl = slots[0]
	}
	st.slotSelected.Set(sl.ID)
	st.slotLoadedID = sl.ID
	st.slotName.Set(sl.Name)
	if sl.Kind == core.SlotKindLibrary {
		st.slotKind.Set(1)
	} else {
		st.slotKind.Set(0)
	}
	flows := st.flows.Peek()
	flowLabel := ""
	if sl.FlowID != "" {
		flowLabel = flowNameByID(flows, sl.FlowID)
	}
	if flowLabel == "" && len(flows) > 0 {
		flowLabel = localizeFlow(flows[0]).Name
	}
	st.slotFlow.Set(flowLabel)
	st.slotOCRSwap.Set(sl.AllowOCRSwap)
	st.slotConfirmReset.Set(false)
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func slotsAreDefault(slots []core.PanelSlot) bool {
	return slices.Equal(slots, core.DefaultPanelSlots())
}

func clearSlotResetGuards(st *settingsState) {
	st.slotConfirmReset.Set(false)
	st.slotCanUndo.Set(false)
	st.slotUndoBackup = nil
}

func slotMicroTag(sl core.PanelSlot, slots []core.PanelSlot, flows []core.Flow) string {
	if sl.Kind == core.SlotKindLibrary && sl.InputSource.Kind == core.InputShared {
		return locales.SlotsTagLibrary()
	}
	switch sl.InputSource.Kind {
	case core.InputShared:
		return locales.SlotsTagShared()
	case core.InputIsolated:
		return locales.SlotsTagIsolated()
	case core.InputScreenshot:
		return locales.SlotsTagScreenshot()
	case core.InputClipboard:
		return locales.SlotsTagClipboard()
	case core.InputSelection:
		return locales.SlotsTagSelection()
	case core.InputSlotOutput, core.InputSlotInput:
		src := slotNameByID(sl.InputSource.FromSlotID, slots, flows)
		return locales.SlotsTagChain(src)
	default:
		return locales.SlotsTagShared()
	}
}

func slotPillWidth(st *settingsState, id string) float32 {
	if el, ok := st.slotEls[id]; ok && el.Valid() {
		if w := el.Bounds().W; w > 10 {
			return w
		}
	}
	return 88
}

func (a *app) handleSlotDragPointer(st *settingsState, slotID string, ev ui.PointerEvent) {
	const (
		dragThreshold = 4
		stripGap      = 6
		edgeClamp     = 40
	)
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		st.selectSlot(slotID)
		if len(st.panelSlots.Peek()) < 2 {
			return
		}
		st.slotPressID = slotID
		st.slotPressStartX = ev.Window.X
		st.slotDragAnchorX = ev.Window.X
		st.slotDragDirty = false
	case ui.PointerMove:
		if st.slotPressID != slotID {
			return
		}
		if st.slotDragID.Peek() == "" {
			if math.Abs(float64(ev.Window.X-st.slotPressStartX)) < dragThreshold {
				return
			}
			st.slotDragID.Set(slotID)
		}
		if st.slotDragID.Peek() != slotID {
			return
		}
		dx := ev.Window.X - st.slotDragAnchorX
		for {
			cur := st.panelSlots.Peek()
			idx := slices.IndexFunc(cur, func(sl core.PanelSlot) bool { return sl.ID == slotID })
			if idx < 0 {
				break
			}
			if dx > 0 && idx < len(cur)-1 {
				step := slotPillWidth(st, cur[idx+1].ID) + stripGap
				if dx > step*0.55 {
					next := append([]core.PanelSlot(nil), cur...)
					next[idx], next[idx+1] = next[idx+1], next[idx]
					st.panelSlots.Set(next)
					st.slotDragAnchorX += step
					dx -= step
					st.slotDragDirty = true
					continue
				}
			} else if dx < 0 && idx > 0 {
				step := slotPillWidth(st, cur[idx-1].ID) + stripGap
				if dx < -step*0.55 {
					next := append([]core.PanelSlot(nil), cur...)
					next[idx], next[idx-1] = next[idx-1], next[idx]
					st.panelSlots.Set(next)
					st.slotDragAnchorX -= step
					dx += step
					st.slotDragDirty = true
					continue
				}
			}
			break
		}
		// Gently clamp visual overscroll at strip edges.
		cur := st.panelSlots.Peek()
		idx := slices.IndexFunc(cur, func(sl core.PanelSlot) bool { return sl.ID == slotID })
		if idx == 0 && dx < -edgeClamp {
			dx = -edgeClamp
		}
		if idx == len(cur)-1 && dx > edgeClamp {
			dx = edgeClamp
		}
		st.slotDragDX.Set(dx)
	case ui.PointerRelease, ui.PointerCancel:
		if st.slotPressID != slotID {
			return
		}
		dirty := st.slotDragDirty
		st.slotPressID = ""
		st.slotDragDirty = false
		st.slotDragID.Set("")
		st.slotDragDX.Set(0)
		if dirty {
			next := append([]core.PanelSlot(nil), st.panelSlots.Peek()...)
			if err := a.kernel.SetPanelSlots(next); err != nil {
				st.slotsStatusErr.Set(true)
				st.slotsStatus.Set(err.Error())
			} else {
				clearSlotResetGuards(st)
				st.slotsStatusErr.Set(false)
				st.slotsStatus.Set("")
			}
		}
	}
}

func (a *app) panelSlotsTab(st *settingsState) {
	c := ui.Current()
	if st.slotSelected.Peek() == "" {
		if slots := st.panelSlots.Peek(); len(slots) > 0 {
			st.selectSlot(slots[0].ID)
		}
	}

	flowNames := func() []string {
		fs := st.flows.Get()
		out := make([]string, len(fs))
		for i, f := range fs {
			out[i] = localizeFlow(f).Name
		}
		return out
	}

	otherSlots := ui.NewMemoFunc(func() []core.PanelSlot {
		cur, _, ok := st.activeSlot()
		if !ok {
			return nil
		}
		var out []core.PanelSlot
		for _, sl := range st.panelSlots.Get() {
			if sl.ID != cur.ID {
				out = append(out, sl)
			}
		}
		return out
	}, slices.Equal)

	// Instant-save watchers for the 4 bound inspector fields.
	// Each compares against the persisted slot so switching selection is a no-op.
	ui.Watch(st.slotName.Get, func(raw, _ string) {
		id := st.slotSelected.Peek()
		if id == "" || id != st.slotLoadedID {
			return
		}
		trimmed := strings.TrimSpace(raw)
		cfg := a.config()
		idx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
		if idx < 0 || cfg.PanelSlots[idx].Name == trimmed {
			return
		}
		a.updatePanelSlot(st, id, func(sl *core.PanelSlot) {
			sl.Name = trimmed
		})
	})
	ui.Watch(st.slotKind.Get, func(v, _ int) {
		id := st.slotSelected.Peek()
		if id == "" || id != st.slotLoadedID {
			return
		}
		desired := core.SlotKindFlow
		if v == 1 {
			desired = core.SlotKindLibrary
		}
		cfg := a.config()
		idx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
		if idx < 0 || cfg.PanelSlots[idx].Kind == desired {
			return
		}
		a.updatePanelSlot(st, id, func(sl *core.PanelSlot) {
			sl.Kind = desired
			if desired == core.SlotKindLibrary {
				sl.FlowID = ""
				sl.AllowOCRSwap = false
			} else if sl.FlowID == "" {
				sl.FlowID = a.resolveFlowIDFromLabel(st, st.slotFlow.Peek())
				if sl.FlowID == "" {
					sl.FlowID = "builtin.translate"
				}
				st.slotFlow.Set(flowNameByID(st.flows.Peek(), sl.FlowID))
			}
		})
	})
	ui.Watch(st.slotFlow.Get, func(fname, _ string) {
		id := st.slotSelected.Peek()
		if id == "" || id != st.slotLoadedID || fname == "" {
			return
		}
		fid := a.resolveFlowIDFromLabel(st, fname)
		if fid == "" {
			return
		}
		cfg := a.config()
		idx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
		if idx < 0 || cfg.PanelSlots[idx].Kind != core.SlotKindFlow || cfg.PanelSlots[idx].FlowID == fid {
			return
		}
		rawFlows := a.kernel.Snapshot().Flows
		oldFlow, hadOld := flowByID(rawFlows, cfg.PanelSlots[idx].FlowID)
		newFlow, hasNew := flowByID(rawFlows, fid)
		wasImage := hadOld && core.FlowIsImageInput(oldFlow)
		nowImage := hasNew && core.FlowIsImageInput(newFlow)
		var syncedSwap bool
		ok := a.updatePanelSlot(st, id, func(sl *core.PanelSlot) {
			sl.FlowID = fid
			if nowImage && !wasImage && sl.InputSource.Kind != core.InputScreenshot {
				sl.InputSource = core.SlotInputSource{Kind: core.InputScreenshot}
			} else if !nowImage && hasNew && newFlow.Input == core.MediaText && sl.InputSource.Kind == core.InputScreenshot {
				sl.InputSource = core.SlotInputSource{Kind: core.InputShared}
				sl.AllowOCRSwap = false
			}
			if !core.SlotSupportsOCRSwap(*sl, rawFlows) {
				sl.AllowOCRSwap = false
			}
			syncedSwap = sl.AllowOCRSwap
		})
		if ok && st.slotSelected.Peek() == id && st.slotOCRSwap.Peek() != syncedSwap {
			st.slotOCRSwap.Set(syncedSwap)
		}
	})
	ui.Watch(st.slotOCRSwap.Get, func(v, _ bool) {
		id := st.slotSelected.Peek()
		if id == "" || id != st.slotLoadedID {
			return
		}
		cfg := a.config()
		idx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
		if idx < 0 || cfg.PanelSlots[idx].Kind != core.SlotKindFlow || cfg.PanelSlots[idx].AllowOCRSwap == v {
			return
		}
		if v && !core.SlotSupportsOCRSwap(cfg.PanelSlots[idx], a.kernel.Snapshot().Flows) {
			st.slotOCRSwap.Set(false)
			return
		}
		a.updatePanelSlot(st, id, func(sl *core.PanelSlot) {
			sl.AllowOCRSwap = v
		})
	})

	ui.Watch(st.tab.Get, func(tab, _ int) {
		if tab != tabPanelSlots {
			st.slotConfirmReset.Set(false)
		}
	})

	// Page header: title + "N / 9" + 2-step Reset Defaults.
	ui.Row().Style(s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Text(locales.SlotsTitle).Style(pageTitle, s.Grow(1))
		ui.Text(func() string {
			return fmt.Sprintf("%d / %d", len(st.panelSlots.Get()), core.MaxPanelSlotsCap)
		}).Style(caption, s.FontSize(12))
		ui.Show(func() bool { return !slotsAreDefault(st.panelSlots.Get()) }, func() {
			ui.Show(st.slotConfirmReset, func() {
				ui.Text(locales.SlotsResetConfirmPrompt).Style(caption, s.TextColor(s.Palette.Danger))
				ui.Button(locales.SlotsResetConfirmBtn).Style(dangerBtnSolid).OnClick(func() { a.resetPanelSlots(st) })
				ui.Button(locales.SlotsResetCancelBtn).Style(smallButton).OnClick(func() { st.slotConfirmReset.Set(false) })
			}, func() {
				ui.Button("").Label(locales.SlotsResetBtn).Style(linkButton, s.Gap(4)).Children(func() {
					btnIcon(iconRotateCcw)
					ui.Text(locales.SlotsResetBtn).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() { st.slotConfirmReset.Set(true) })
			})
		})
	})

	// 1-click Undo banner shown right after Reset Defaults.
	ui.Show(st.slotCanUndo, func() {
		ui.Row().Style(
			s.Direction(s.Horizontal), s.Align(s.Center), s.Width(s.Fill), s.Gap(10),
			s.Padding(8, 12), s.Radius(8),
			s.Background(s.Palette.Accent.Alpha(0.08)),
			s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.28)),
		).Children(func() {
			ui.Text(locales.SlotsResetDoneHint).Style(caption, s.TextColor(s.Palette.Text), s.Grow(1))
			ui.Button(locales.SlotsUndoResetBtn).Style(smallButton).OnClick(func() { a.undoResetPanelSlots(st) })
		})
	})

	// Section 1: Live WYSIWYG Panel Top-Bar Preview Strip.
	ui.Column().Style(s.Gap(6), s.Width(s.Fill)).Children(func() {
		ui.Text(locales.SlotsPreviewHint).Style(caption)
		ui.Row().Style(slotPreviewBar).Children(func() {
			ui.Icon(iconBrandMark).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent), s.NoShrink(true))
			ui.Row().Style(slotPreviewStrip).Scrollbars(false).Children(func() {
				ui.For(st.panelSlots, func(sl core.PanelSlot) string { return sl.ID }, func(sl core.PanelSlot) {
					slotID := sl.ID
					var pillEl ui.Element
					ui.OnCleanup(func() {
						delete(st.slotEls, slotID)
					})
					ui.Button("").Ref(&pillEl).Label(func() string {
						cur, _, ok := st.slotByID(slotID)
						if !ok {
							cur = sl
						}
						return locales.SlotsEditLabel(slotDisplayName(cur, st.flows.Get()))
					}).Style(
						s.Dynamic(func() s.Attr {
							if st.slotDragID.Get() == slotID {
								return slotPillDragging
							}
							if cur, _, ok := st.activeSlot(); ok && cur.ID == slotID {
								return slotPillOn
							}
							return slotPill
						}),
						s.Dynamic(func() s.Attr {
							if st.slotDragID.Get() == slotID {
								return slotPillDragTransition
							}
							return slotPillTransition
						}),
						s.X(func() float32 {
							if st.slotDragID.Get() == slotID {
								return st.slotDragDX.Get()
							}
							return 0
						}),
					).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(5), s.Align(s.Center)).Children(func() {
							ui.Icon(iconGrip).Style(s.Width(11), s.Height(11), s.NoShrink(true), s.TextColor(func() s.Color {
								if st.slotDragID.Get() == slotID {
									return s.Palette.Accent
								}
								if cur, _, ok := st.activeSlot(); ok && cur.ID == slotID {
									return s.Palette.Accent.Alpha(0.75)
								}
								return s.Palette.TextMuted.Alpha(0.55)
							}))
							ui.Column().Style(s.Gap(2), s.Align(s.Start)).Children(func() {
								ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Align(s.Center)).Children(func() {
									ui.Text(func() string {
										cur, _, ok := st.slotByID(slotID)
										if !ok {
											cur = sl
										}
										return slotDisplayName(cur, st.flows.Get())
									}).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.NoWrap(true), s.MaxLines(1))
									ui.Text(func() string {
										_, idx, ok := st.slotByID(slotID)
										if !ok || idx < 0 || idx >= core.MaxPanelSlotsCap {
											return ""
										}
										return ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(idx))
									}).Style(s.FontSize(10), s.NoWrap(true), s.TextColor(func() s.Color {
										if cur, _, ok := st.activeSlot(); ok && cur.ID == slotID {
											return s.Palette.Accent
										}
										return s.Palette.TextMuted
									}))
								})
								ui.Text(func() string {
									cur, _, ok := st.slotByID(slotID)
									if !ok {
										cur = sl
									}
									return slotMicroTag(cur, st.panelSlots.Get(), st.flows.Get())
								}).Style(s.FontSize(10), s.NoWrap(true), s.MaxLines(1), s.TextColor(func() s.Color {
									if cur, _, ok := st.activeSlot(); ok && cur.ID == slotID {
										return s.Palette.Accent
									}
									return s.Palette.TextMuted
								}))
							})
						})
					}).OnPointer(func(ev ui.PointerEvent) {
						a.handleSlotDragPointer(st, slotID, ev)
					}).OnClick(func() { st.selectSlot(slotID) })
					if st.slotEls == nil {
						st.slotEls = map[string]ui.Element{}
					}
					st.slotEls[slotID] = pillEl
				})
			})
			ui.Button("").Label(locales.SlotsAddBtn).Style(slotAddBtn).Disabled(func() bool {
				return len(st.panelSlots.Get()) >= core.MaxPanelSlotsCap
			}).Children(func() {
				ui.Icon(iconPlus).Style(s.Width(14), s.Height(14))
			}).OnClick(func() { a.addPanelSlot(st) })
		})
	})

	// Section 2: Focused Inspector Card for the currently selected slot.
	ui.Show(func() bool { return len(st.panelSlots.Get()) > 0 }, func() {
		ui.Column().Style(slotInspectorCard).Children(func() {
			// Card Header: ⌘N badge + slot title + ←/→ reorder + Delete.
			ui.Row().Style(settingRow).Children(func() {
				ui.Text(func() string {
					_, idx, ok := st.activeSlot()
					if !ok || idx < 0 || idx >= core.MaxPanelSlotsCap {
						return ""
					}
					return ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(idx))
				}).Style(slotIdxBadge)
				ui.Text(func() string {
					cur, _, ok := st.activeSlot()
					if !ok {
						return ""
					}
					return slotDisplayName(cur, st.flows.Get())
				}).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1), s.NoWrap(true), s.MaxLines(1))
				ui.Button("").Label(locales.SlotsMoveLeft).Style(slotMoveBtn).Disabled(func() bool {
					_, idx, ok := st.activeSlot()
					return !ok || idx <= 0
				}).Children(func() {
					btnIcon(iconArrowLeft)
				}).OnClick(func() {
					if cur, _, ok := st.slotByIDPeek(st.slotSelected.Peek()); ok {
						a.movePanelSlot(st, cur.ID, -1)
					}
				})
				ui.Button("").Label(locales.SlotsMoveRight).Style(slotMoveBtn).Disabled(func() bool {
					_, idx, ok := st.activeSlot()
					return !ok || idx >= len(st.panelSlots.Get())-1
				}).Children(func() {
					btnIcon(iconArrowRight)
				}).OnClick(func() {
					if cur, _, ok := st.slotByIDPeek(st.slotSelected.Peek()); ok {
						a.movePanelSlot(st, cur.ID, 1)
					}
				})
				ui.Button("").Label(func() string {
					cur, _, ok := st.activeSlot()
					if !ok {
						return locales.SlotsDeleteBtn()
					}
					return locales.SlotsDeleteLabel(slotDisplayName(cur, st.flows.Get()))
				}).Style(dangerBtnText, s.Gap(4)).Disabled(func() bool {
					return len(st.panelSlots.Get()) <= core.MinPanelSlots
				}).Children(func() {
					btnIcon(iconTrash)
					ui.Text(locales.SlotsDeleteBtn).Style(s.NoWrap(true), s.MaxLines(1))
				}).OnClick(func() {
					if cur, _, ok := st.slotByIDPeek(st.slotSelected.Peek()); ok {
						a.deletePanelSlot(st, cur.ID)
					}
				})
			})

			// Row 1: Display Name (left) + Tab Type segmented (right).
			ui.Row().Style(s.Direction(s.Horizontal), s.Gap(14), s.Width(s.Fill), s.Align(s.Start)).Children(func() {
				ui.Column().Style(s.Grow(1), s.Width(0)).Children(func() {
					labeled(locales.SlotsNameLabel, func() {
						ui.TextInput(st.slotName).Placeholder(locales.SlotsNamePlaceholder).Label(locales.SlotsNameLabel).Style(fieldStyle)
					})
				})
				ui.Column().Style(s.NoShrink(true)).Children(func() {
					labeled(locales.SlotsKindLabel, func() {
						ui.Dynamic(func() {
							_ = c.Locale()
							ui.Segmented(st.slotKind, locales.SlotsKindFlow(), locales.SlotsKindLibrary()).Label(locales.SlotsKindLabel)
						})
					})
				})
			})

			// Row 2: Bound Pipeline (when kind == fixed flow).
			ui.Show(func() bool { return st.slotKind.Get() == 0 }, func() {
				ui.Column().Style(s.Gap(4), s.Width(s.Fill)).Children(func() {
					labeled(locales.SlotsFlowLabel, func() {
						ui.Select(st.slotFlow, flowNames).Label(locales.SlotsFlowLabel).Style(s.FontSize(12), s.Width(s.Fill))
					})
					ui.Text(locales.SlotsFlowNote).Style(caption)
				})
			})

			// Conditional: allow inline OCR pipeline switcher on screenshot / image-flow slots.
			ui.Show(func() bool {
				cur, _, ok := st.activeSlot()
				return ok && core.SlotSupportsOCRSwap(cur, st.flows.Get())
			}, func() {
				settingRowView(locales.SlotsAllowOCRSwap, locales.SlotsAllowOCRSwapNote, func() {
					ui.Switch(st.slotOCRSwap, "").Label(locales.SlotsAllowOCRSwap)
				})
			})

			ui.Divider()

			// Section: Grouped Input Source chips.
			ui.Column().Style(s.Gap(8), s.Width(s.Fill)).Children(func() {
				ui.Text(locales.SlotsInputSourceLabel).Style(s.FontSize(12), s.FontWeight(s.Semibold))

				// Row 1: Common input sources.
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text(locales.SlotsInputGroupCommon).Style(caption, s.Width(58), s.NoShrink(true))
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Grow(1), s.Width(0)).Children(func() {
						for _, kind := range commonInputSourceKinds {
							k := kind
							ui.Button(func() string { return inputSourceLabel(k) }).Style(s.Dynamic(func() s.Attr {
								if cur, _, ok := st.activeSlot(); ok && cur.InputSource.Kind == k {
									return slotChipOn
								}
								return slotChip
							})).OnClick(func() {
								if id := st.slotSelected.Peek(); id != "" {
									a.setSlotInputSource(st, id, k)
								}
							})
						}
					})
				})

				// Row 2: Cross-tab chaining sources.
				ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
					ui.Text(locales.SlotsInputGroupChain).Style(caption, s.Width(58), s.NoShrink(true))
					ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Grow(1), s.Width(0)).Children(func() {
						for _, kind := range chainInputSourceKinds {
							k := kind
							ui.Button(func() string { return inputSourceLabel(k) }).Style(s.Dynamic(func() s.Attr {
								if cur, _, ok := st.activeSlot(); ok && cur.InputSource.Kind == k {
									return slotChipOn
								}
								return slotChip
							})).Disabled(func() bool {
								return len(st.panelSlots.Get()) < 2
							}).OnClick(func() {
								if id := st.slotSelected.Peek(); id != "" {
									a.setSlotInputSource(st, id, k)
								}
							})
						}
					})
				})

				// Conditional Warm Inset Box for Cross-Tab Source Picker.
				ui.Show(func() bool {
					cur, _, ok := st.activeSlot()
					if !ok || len(st.panelSlots.Get()) < 2 {
						return false
					}
					return cur.InputSource.Kind == core.InputSlotOutput || cur.InputSource.Kind == core.InputSlotInput
				}, func() {
					ui.Column().Style(slotChainBox).Children(func() {
						ui.Row().Style(s.Direction(s.Horizontal), s.Gap(8), s.Align(s.Center), s.Width(s.Fill)).Children(func() {
							ui.Text(locales.SlotsFromSlotLabel).Style(caption, s.NoShrink(true))
							ui.Row().Style(s.Direction(s.Horizontal), s.Gap(6), s.Wrap(true), s.Grow(1), s.Width(0)).Children(func() {
								ui.For(otherSlots, func(sl core.PanelSlot) string { return sl.ID }, func(sl core.PanelSlot) {
									otherID := sl.ID
									ui.Button(func() string {
										other, idx, ok := st.slotByID(otherID)
										if !ok {
											other = sl
										}
										name := slotDisplayName(other, st.flows.Get())
										key := ""
										if ok && idx >= 0 && idx < core.MaxPanelSlotsCap {
											key = " " + ui.ShortcutText(ui.Cmd, ui.Key1+ui.Key(idx))
										}
										if cur, _, active := st.activeSlot(); active && cur.InputSource.FromSlotID == otherID {
											return name + key + " ✓"
										}
										return name + key
									}).Style(s.Dynamic(func() s.Attr {
										if cur, _, active := st.activeSlot(); active && cur.InputSource.FromSlotID == otherID {
											return slotSourcePillOn
										}
										return slotSourcePill
									})).OnClick(func() {
										if id := st.slotSelected.Peek(); id != "" {
											a.setSlotFromSlot(st, id, otherID)
										}
									})
								})
							})
						})
						ui.Text(func() string {
							cur, _, ok := st.activeSlot()
							if !ok {
								return ""
							}
							srcName := slotNameByID(cur.InputSource.FromSlotID, st.panelSlots.Get(), st.flows.Get())
							if cur.InputSource.Kind == core.InputSlotInput {
								return locales.SlotsChainInputDesc(srcName)
							}
							return locales.SlotsChainOutputDesc(srcName)
						}).Style(caption)
					})
				}, func() {
					ui.Text(func() string {
						cur, _, ok := st.activeSlot()
						if !ok {
							return ""
						}
						return inputSourceNote(cur.InputSource.Kind)
					}).Style(caption)
				})
			})
		})
	})

	ui.Show(func() bool { return st.slotsStatus.Get() != "" }, func() {
		ui.Text(st.slotsStatus).Style(caption, s.TextColor(func() s.Color {
			if st.slotsStatusErr.Get() {
				return s.Palette.Danger
			}
			return s.Palette.TextMuted
		}))
	})

	ui.Text(func() string {
		return locales.SlotsFooterHint(core.MaxPanelSlotsCap, ui.ShortcutText(ui.Cmd, ui.Key1)+"–9")
	}).Style(caption)
}

func (a *app) resolveFlowIDFromLabel(st *settingsState, label string) string {
	for _, f := range st.flows.Peek() {
		if localizeFlow(f).Name == label || f.ID == label {
			return f.ID
		}
	}
	return ""
}

func (a *app) updatePanelSlot(st *settingsState, id string, mutate func(*core.PanelSlot)) bool {
	cfg := a.config()
	next := append([]core.PanelSlot(nil), cfg.PanelSlots...)
	idx := slices.IndexFunc(next, func(sl core.PanelSlot) bool { return sl.ID == id })
	if idx < 0 {
		return false
	}
	mutate(&next[idx])
	if err := a.kernel.SetPanelSlots(next); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return false
	}
	clearSlotResetGuards(st)
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
	return true
}

func (a *app) setSlotInputSource(st *settingsState, id string, kind core.InputSourceKind) {
	cfg := a.config()
	next := append([]core.PanelSlot(nil), cfg.PanelSlots...)
	idx := slices.IndexFunc(next, func(sl core.PanelSlot) bool { return sl.ID == id })
	if idx < 0 {
		return
	}
	fromID := ""
	if kind == core.InputSlotOutput || kind == core.InputSlotInput {
		// Keep existing valid FromSlotID if possible; otherwise pick first valid candidate.
		prev := next[idx].InputSource.FromSlotID
		allFlows := a.kernel.Snapshot().Flows
		candidates := make([]string, 0, len(next))
		if prev != "" && prev != id {
			candidates = append(candidates, prev)
		}
		for _, other := range next {
			if other.ID != id && other.ID != prev {
				candidates = append(candidates, other.ID)
			}
		}
		for _, cand := range candidates {
			trial := append([]core.PanelSlot(nil), next...)
			trial[idx].InputSource = core.SlotInputSource{Kind: kind, FromSlotID: cand}
			if core.ValidatePanelSlots(trial, allFlows) == nil {
				fromID = cand
				break
			}
		}
		if fromID == "" && len(candidates) > 0 {
			fromID = candidates[0]
		}
	}
	next[idx].InputSource = core.SlotInputSource{Kind: kind, FromSlotID: fromID}
	allFlows := a.kernel.Snapshot().Flows
	if !core.SlotSupportsOCRSwap(next[idx], allFlows) {
		next[idx].AllowOCRSwap = false
	}
	if err := a.kernel.SetPanelSlots(next); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	if st.slotSelected.Peek() == id && st.slotOCRSwap.Peek() != next[idx].AllowOCRSwap {
		st.slotOCRSwap.Set(next[idx].AllowOCRSwap)
	}
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func (a *app) setSlotFromSlot(st *settingsState, id, fromID string) {
	a.updatePanelSlot(st, id, func(sl *core.PanelSlot) {
		sl.InputSource.FromSlotID = fromID
	})
}

func (a *app) addPanelSlot(st *settingsState) {
	cfg := a.config()
	if len(cfg.PanelSlots) >= core.MaxPanelSlotsCap {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(locales.SlotsPinAtCap(core.MaxPanelSlotsCap))
		return
	}
	nextSlots := append([]core.PanelSlot(nil), cfg.PanelSlots...)
	// Pick a sensible unused flow (preferring user custom flows, then built-in flows).
	all := localizeFlows(a.kernel.Snapshot().Flows)
	pinned := map[string]bool{}
	for _, sl := range nextSlots {
		if sl.Kind == core.SlotKindFlow {
			pinned[sl.FlowID] = true
		}
	}
	pick := "builtin.parallel_summary"
	for _, f := range all {
		if !f.Builtin && !pinned[f.ID] {
			pick = f.ID
			break
		}
	}
	if pinned[pick] {
		for _, f := range all {
			if !pinned[f.ID] {
				pick = f.ID
				break
			}
		}
	}
	inKind := core.InputShared
	allowSwap := false
	if f, ok := flowByID(all, pick); ok && core.FlowIsImageInput(f) {
		inKind = core.InputScreenshot
		allowSwap = true
	}
	newID := nextUniqueSlotID(nextSlots)
	newSlot := core.PanelSlot{
		ID:           newID,
		Kind:         core.SlotKindFlow,
		FlowID:       pick,
		InputSource:  core.SlotInputSource{Kind: inKind},
		AllowOCRSwap: allowSwap,
	}
	nextSlots = append(nextSlots, newSlot)
	if err := a.kernel.SetPanelSlots(nextSlots); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	clearSlotResetGuards(st)
	st.panelSlots.Set(nextSlots)
	st.selectSlot(newSlot.ID)
}

func nextUniqueSlotID(slots []core.PanelSlot) string {
	used := map[string]bool{}
	for _, sl := range slots {
		used[sl.ID] = true
	}
	for n := 1; ; n++ {
		id := "slot.custom_" + strconv.Itoa(n)
		if !used[id] {
			return id
		}
	}
}

func (a *app) pinFlowToPanel(st *settingsState, f core.Flow) {
	cfg := a.config()
	if slices.ContainsFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool {
		return sl.Kind == core.SlotKindFlow && sl.FlowID == f.ID
	}) {
		return
	}
	if len(cfg.PanelSlots) >= core.MaxPanelSlotsCap {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(locales.SlotsPinAtCap(core.MaxPanelSlotsCap))
		return
	}
	inKind := core.InputShared
	if core.FlowIsImageInput(f) {
		inKind = core.InputScreenshot
	}
	nextSlots, _ := core.InsertPinnedPanelSlot(cfg.PanelSlots, core.PanelSlot{
		ID:          nextUniqueSlotID(cfg.PanelSlots),
		Kind:        core.SlotKindFlow,
		FlowID:      f.ID,
		InputSource: core.SlotInputSource{Kind: inKind},
	})
	if err := a.kernel.SetPanelSlots(nextSlots); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	clearSlotResetGuards(st)
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func (a *app) movePanelSlot(st *settingsState, id string, delta int) {
	cfg := a.config()
	next := append([]core.PanelSlot(nil), cfg.PanelSlots...)
	i := slices.IndexFunc(next, func(sl core.PanelSlot) bool { return sl.ID == id })
	j := i + delta
	if i < 0 || j < 0 || j >= len(next) {
		return
	}
	next[i], next[j] = next[j], next[i]
	if err := a.kernel.SetPanelSlots(next); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	clearSlotResetGuards(st)
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func (a *app) deletePanelSlot(st *settingsState, id string) {
	cfg := a.config()
	if len(cfg.PanelSlots) <= core.MinPanelSlots {
		return
	}
	oldIdx := slices.IndexFunc(cfg.PanelSlots, func(sl core.PanelSlot) bool { return sl.ID == id })
	next := make([]core.PanelSlot, 0, len(cfg.PanelSlots)-1)
	for _, sl := range cfg.PanelSlots {
		if sl.ID != id {
			// Heal any slot referencing the removed slot to isolated.
			if (sl.InputSource.Kind == core.InputSlotOutput || sl.InputSource.Kind == core.InputSlotInput) && sl.InputSource.FromSlotID == id {
				sl.InputSource = core.SlotInputSource{Kind: core.InputIsolated}
			}
			next = append(next, sl)
		}
	}
	if err := a.kernel.SetPanelSlots(next); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	clearSlotResetGuards(st)
	st.panelSlots.Set(next)
	if st.slotSelected.Peek() == id && len(next) > 0 {
		pickIdx := oldIdx
		if pickIdx < 0 {
			pickIdx = 0
		}
		if pickIdx >= len(next) {
			pickIdx = len(next) - 1
		}
		st.selectSlot(next[pickIdx].ID)
	}
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func (a *app) resetPanelSlots(st *settingsState) {
	prev := append([]core.PanelSlot(nil), a.config().PanelSlots...)
	defaults := core.DefaultPanelSlots()
	if err := a.kernel.SetPanelSlots(defaults); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	st.panelSlots.Set(defaults)
	st.selectSlot(defaults[0].ID)
	st.slotConfirmReset.Set(false)
	st.slotUndoBackup = prev
	st.slotCanUndo.Set(len(prev) > 0 && !slotsAreDefault(prev))
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}

func (a *app) undoResetPanelSlots(st *settingsState) {
	if len(st.slotUndoBackup) == 0 {
		return
	}
	prev := append([]core.PanelSlot(nil), st.slotUndoBackup...)
	if err := a.kernel.SetPanelSlots(prev); err != nil {
		st.slotsStatusErr.Set(true)
		st.slotsStatus.Set(localizeCoreError(err))
		return
	}
	st.panelSlots.Set(prev)
	st.selectSlot(prev[0].ID)
	clearSlotResetGuards(st)
	st.slotsStatus.Set("")
	st.slotsStatusErr.Set(false)
}
