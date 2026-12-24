package main

import (
	"errors"
	"strconv"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/locales"
	"github.com/egoist/mygo/ui"
)

func localizedThemeLabels() []string {
	return []string{locales.AppearanceThemeLight(), locales.AppearanceThemeDark(), locales.AppearanceThemeSystem()}
}

func localizedFontSizeLabels() []string {
	return []string{locales.AppearanceFontSmall(), locales.AppearanceFontMedium(), locales.AppearanceFontLarge()}
}

func localizedFlowInputLabels() []string {
	return []string{locales.FlowsInputText(), locales.FlowsInputImage(), locales.FlowsInputAny()}
}

func localizedKindName(kind string) string {
	switch kind {
	case kindQwen:
		return locales.KindQwen()
	case kindCustom:
		return locales.KindCustom()
	default:
		return core.KindName(kind)
	}
}

func kindOfLocalized(name string) string {
	switch name {
	case locales.KindQwen(), core.KindName(kindQwen), "通义千问", "通義千問", "Qwen":
		return kindQwen
	case locales.KindCustom(), core.KindName(kindCustom), "OpenAI 兼容", "OpenAI 相容", "OpenAI-Compatible":
		return kindCustom
	}
	for _, k := range providerKinds {
		if k.Name == name || strings.EqualFold(k.Kind, name) {
			return k.Kind
		}
	}
	return kindCustom
}

func localizedProviderBadge(ps core.ProviderStatus) string {
	if ps.Provider.Kind == kindChatGPT {
		if ps.AuthState == "session" {
			if ps.AccountName != "" {
				return locales.ProvidersSignedInAs(ps.AccountName)
			}
			return locales.ProvidersSignedIn()
		}
		return locales.ProvidersBadgeNotSignedIn()
	}
	if ps.Provider.Kind == kindWorkbuddy {
		if ps.AuthState == "session" {
			if ps.AccountName != "" {
				return locales.ProvidersSignedInAs(ps.AccountName)
			}
			return locales.ProvidersSignedIn()
		}
		if ps.HasKey && ps.MaskedKey != "" {
			return locales.ProvidersBadgeKeySaved(ps.MaskedKey)
		}
		return locales.ProvidersBadgeNotSignedIn()
	}
	if ps.HasKey && ps.MaskedKey != "" {
		return locales.ProvidersBadgeKeySaved(ps.MaskedKey)
	}
	if core.IsKeylessKind(ps.Provider.Kind) {
		if core.IsLoopbackBaseURL(ps.Provider.BaseURL) {
			return locales.ProvidersBadgeKeyless()
		}
		return locales.ProvidersBadgeKeyOptional()
	}
	return locales.ProvidersBadgeNoKey()
}

func localizedRewriteStyleName(idx int) string {
	switch idx {
	case 0:
		return locales.RewriteFormal()
	case 1:
		return locales.RewriteConcise()
	case 2:
		return locales.RewriteFriendly()
	case 3:
		return locales.RewriteEmail()
	case 4:
		return locales.RewriteBullets()
	default:
		if idx >= 0 && idx < len(rewriteStyles) {
			return rewriteStyles[idx].Name
		}
		return ""
	}
}

func rewriteStyleIndexFromLabel(label string) int {
	for i, rw := range rewriteStyles {
		if label == localizedRewriteStyleName(i) || label == rw.Name {
			return i
		}
	}
	return -1
}

func localizedBuiltinStepName(flowID, stepID, fallback string) string {
	switch flowID {
	case "builtin.ocr_translate":
		switch stepID {
		case "ocr":
			return locales.BuiltinStepOCR()
		case "translate":
			return locales.BuiltinStepTranslate()
		}
	case "builtin.ocr_academic":
		switch stepID {
		case "ocr":
			return locales.BuiltinStepOCR()
		case "unwrap":
			return locales.BuiltinStepUnwrap()
		case "translation":
			return locales.BuiltinStepAcademicTrans()
		case "points":
			return locales.BuiltinStepPointsTerms()
		}
	case "builtin.parallel_summary":
		switch stepID {
		case "translation":
			return locales.BuiltinStepTransShort()
		case "points":
			return locales.BuiltinStepPointsShort()
		}
	case "builtin.dual_rewrite":
		switch stepID {
		case "formal":
			return locales.RewriteFormal()
		case "concise":
			return locales.RewriteConcise()
		}
	case "builtin.translate":
		if stepID == "translate" {
			return locales.ModeTranslate()
		}
	case "builtin.rewrite":
		if stepID == "rewrite" {
			return locales.ModeRewrite()
		}
	}
	return fallback
}

// localizeFlow returns a display copy of f with built-in names/descriptions
// localized for the active UI language; user-authored flows are untouched.
func localizeFlow(f core.Flow) core.Flow {
	if !f.Builtin {
		return f
	}
	out := f
	switch f.ID {
	case "builtin.ocr_translate":
		out.Name = locales.BuiltinFlowOCRTranslateName()
		out.Description = locales.BuiltinFlowOCRTranslateDesc()
	case "builtin.ocr_academic":
		out.Name = locales.BuiltinFlowOCRAcademicName()
		out.Description = locales.BuiltinFlowOCRAcademicDesc()
	case "builtin.parallel_summary":
		out.Name = locales.BuiltinFlowParallelSummaryName()
		out.Description = locales.BuiltinFlowParallelSummaryDesc()
	case "builtin.dual_rewrite":
		out.Name = locales.BuiltinFlowDualRewriteName()
		out.Description = locales.BuiltinFlowDualRewriteDesc()
	case "builtin.translate":
		out.Name = locales.BuiltinFlowTranslateName()
		out.Description = locales.BuiltinFlowTranslateDesc()
	case "builtin.rewrite":
		out.Name = locales.BuiltinFlowRewriteName()
		out.Description = locales.BuiltinFlowRewriteDesc()
	case "builtin.academic":
		out.Name = locales.BuiltinTplAcademicName()
		out.Description = locales.BuiltinTplAcademicDesc()
	case "builtin.email":
		out.Name = locales.BuiltinTplEmailName()
		out.Description = locales.BuiltinTplEmailDesc()
	case "builtin.points":
		out.Name = locales.BuiltinTplPointsName()
		out.Description = locales.BuiltinTplPointsDesc()
	}
	if len(f.Stages) > 0 {
		out.Stages = make([]core.FlowStage, len(f.Stages))
		for si, sg := range f.Stages {
			ns := sg
			ns.Steps = make([]core.FlowStep, len(sg.Steps))
			for pi, step := range sg.Steps {
				st := step
				if step.ID == "template" {
					st.Name = out.Name
				} else {
					st.Name = localizedBuiltinStepName(f.ID, step.ID, step.Name)
				}
				ns.Steps[pi] = st
			}
			out.Stages[si] = ns
		}
	}
	return out
}

func localizeFlows(fs []core.Flow) []core.Flow {
	out := make([]core.Flow, len(fs))
	for i, f := range fs {
		out[i] = localizeFlow(f)
	}
	return out
}

func localizeCoreError(err error) string {
	if err == nil {
		return ""
	}
	var stageErr *core.StageError
	if errors.As(err, &stageErr) {
		return locales.ErrFlowStageFailed(stageErr.Stage, localizeCoreError(stageErr.Err))
	}
	var saveKeyErr *core.SaveAPIKeyError
	if errors.As(err, &saveKeyErr) {
		return locales.ErrSaveAPIKeyFailed(localizeCoreError(saveKeyErr.Err))
	}
	var vaultErr *core.VaultKeyError
	if errors.As(err, &vaultErr) {
		if vaultErr.Err != nil {
			return locales.ErrNoVaultKeyDetail(vaultErr.Err.Error())
		}
		return locales.ErrNoVaultKey()
	}
	var wbRefreshErr *core.WBRefreshError
	if errors.As(err, &wbRefreshErr) {
		return locales.ErrWBRefreshFailed(localizeCoreError(wbRefreshErr.Err))
	}

	settingsKey := ui.ShortcutText(ui.Cmd, ui.KeyComma)
	switch {
	case errors.Is(err, core.ErrNoAPIKey):
		return locales.ErrNoAPIKey(settingsKey)
	case errors.Is(err, core.ErrNoModel):
		return locales.ErrNoModel(settingsKey)
	case errors.Is(err, core.ErrNoProvider):
		return locales.ErrNoProvider(settingsKey)
	case errors.Is(err, core.ErrEmptyOCR):
		return locales.ErrEmptyOCR()
	case errors.Is(err, core.ErrOCRImageRequired):
		return locales.ErrOCRImageRequired()
	case errors.Is(err, core.ErrTemplateDraft):
		return locales.ErrTemplateDraft()
	case errors.Is(err, core.ErrInvalidTargetLang):
		return locales.ErrInvalidTargetLang()
	case errors.Is(err, core.ErrInvalidCustomTargetLang):
		return locales.ErrInvalidCustomTargetLang()
	case errors.Is(err, core.ErrNoBranchesRun):
		return locales.ErrFlowNoBranchesRun()
	case errors.Is(err, core.ErrFlowNeedsImage):
		return locales.ErrFlowNeedsImage()
	case errors.Is(err, core.ErrFlowNotFound):
		return locales.ErrFlowNotFound()
	case errors.Is(err, core.ErrStepProviderNotFound):
		return locales.ErrStepProviderNotFound()
	case errors.Is(err, core.ErrHTTPBlockDisabled):
		return locales.ErrHTTPBlockDisabled()
	case errors.Is(err, core.ErrCommandBlockDisabled):
		return locales.ErrCommandBlockDisabled()
	case errors.Is(err, core.ErrNoVaultKey):
		return locales.ErrNoVaultKey()
	case errors.Is(err, core.ErrWBExpired):
		return locales.ErrWBExpired()
	case errors.Is(err, core.ErrWBNotSignedIn):
		return locales.ErrWBNotSignedIn()
	case errors.Is(err, core.ErrInvalidBaseURL):
		return locales.ErrInvalidBaseURL()
	case errors.Is(err, core.ErrProviderNotFound):
		return locales.ErrProviderNotFound()
	case errors.Is(err, core.ErrKeepOneProvider):
		return locales.ErrKeepOneProvider()
	case errors.Is(err, core.ErrInvalidHexColor):
		return locales.ErrInvalidHexColor()
	case errors.Is(err, core.ErrMaxCustomThemes):
		return locales.ErrMaxCustomThemes()
	case errors.Is(err, core.ErrBuiltinThemeImmutable):
		return locales.ErrBuiltinThemeImmutable()
	case errors.Is(err, core.ErrThemeNotFound):
		return locales.ErrThemeNotFound()
	case errors.Is(err, core.ErrThemeDraftEmptyPrompt):
		return locales.ErrThemeDraftEmptyPrompt()
	case errors.Is(err, core.ErrThemeDraftInvalidJSON):
		return locales.ErrThemeDraftInvalidJSON()
	case errors.Is(err, core.ErrThemeDraftMissingAccent):
		return locales.ErrThemeDraftMissingAccent()
	case errors.Is(err, errNoCaptureTool):
		return locales.ErrLinuxNoCaptureTool()
	case errors.Is(err, core.ErrProviderNoTTS):
		return locales.TtsProviderUnsupportedWarn()
	default:
		return err.Error()
	}
}

func slotDisplayName(sl core.PanelSlot, flows []core.Flow) string {
	if name := strings.TrimSpace(sl.Name); name != "" {
		return name
	}
	if sl.Kind == core.SlotKindLibrary {
		return locales.ModeFlows()
	}
	switch sl.ID {
	case "slot.translate":
		if sl.FlowID == "builtin.translate" {
			return locales.ModeTranslate()
		}
	case "slot.rewrite":
		if sl.FlowID == "builtin.rewrite" {
			return locales.ModeRewrite()
		}
	case "slot.ocr":
		if sl.InputSource.Kind == core.InputScreenshot || flowIsImage(flows, sl.FlowID) {
			return locales.ModeOCR()
		}
	}
	switch sl.FlowID {
	case "builtin.translate":
		return locales.ModeTranslate()
	case "builtin.rewrite":
		return locales.ModeRewrite()
	}
	if f, ok := flowByID(flows, sl.FlowID); ok {
		return localizeFlow(f).Name
	}
	return sl.ID
}

func inputSourceLabel(k core.InputSourceKind) string {
	switch k {
	case core.InputShared:
		return locales.InputSrcShared()
	case core.InputIsolated:
		return locales.InputSrcIsolated()
	case core.InputSelection:
		return locales.InputSrcSelection()
	case core.InputClipboard:
		return locales.InputSrcClipboard()
	case core.InputScreenshot:
		return locales.InputSrcScreenshot()
	case core.InputSlotOutput:
		return locales.InputSrcSlotOutput()
	case core.InputSlotInput:
		return locales.InputSrcSlotInput()
	default:
		return string(k)
	}
}

func inputSourceKindFromLabel(label string) core.InputSourceKind {
	for _, k := range core.AllInputSourceKinds {
		if label == inputSourceLabel(k) || label == string(k) {
			return k
		}
	}
	return core.InputShared
}

func inputSourceNote(k core.InputSourceKind) string {
	switch k {
	case core.InputShared:
		return locales.InputSrcSharedNote()
	case core.InputIsolated:
		return locales.InputSrcIsolatedNote()
	case core.InputSelection:
		return locales.InputSrcSelectionNote()
	case core.InputClipboard:
		return locales.InputSrcClipboardNote()
	case core.InputScreenshot:
		return locales.InputSrcScreenshotNote()
	case core.InputSlotOutput:
		return locales.InputSrcSlotOutputNote()
	case core.InputSlotInput:
		return locales.InputSrcSlotInputNote()
	default:
		return ""
	}
}

func inputSourceShortBadge(sl core.PanelSlot, slots []core.PanelSlot, flows []core.Flow) string {
	switch sl.InputSource.Kind {
	case core.InputIsolated:
		return locales.PanelInputIsolatedBadge()
	case core.InputClipboard:
		return locales.PanelInputClipboardBadge()
	case core.InputSelection:
		return locales.PanelInputSelectionBadge()
	case core.InputSlotOutput:
		return locales.PanelInputFromOutputBadge(slotNameByID(sl.InputSource.FromSlotID, slots, flows))
	case core.InputSlotInput:
		return locales.PanelInputFromInputBadge(slotNameByID(sl.InputSource.FromSlotID, slots, flows))
	default:
		return ""
	}
}

func slotNameByID(id string, slots []core.PanelSlot, flows []core.Flow) string {
	for _, sl := range slots {
		if sl.ID == id {
			return slotDisplayName(sl, flows)
		}
	}
	return id
}

func cmdModeRangeText(count int) string {
	if count <= 1 {
		return ui.ShortcutText(ui.Cmd, ui.Key1)
	}
	if count > core.MaxPanelSlotsCap {
		count = core.MaxPanelSlotsCap
	}
	return ui.ShortcutText(ui.Cmd, ui.Key1) + "–" + strconv.Itoa(count)
}
