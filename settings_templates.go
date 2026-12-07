package main

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *app) templatesTab(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.Text("提示词模板").Style(pageTitle, s.Grow(1))
		ui.Button("用 AI 帮我写").Style(smallButton).OnClick(func() {
			st.editTemplate(a, newTemplateID)
			st.tStatus.Set("描述你的需求，AI 会写好模板草稿")
		})
		ui.PrimaryButton("+ 新建模板").Style(smallButton).OnClick(func() { st.editTemplate(a, newTemplateID) })
	})
	ui.Show(func() bool { return st.tplEditing.Get() != "" }, func() { a.templateEditor(st) }, func() { a.templateList(st) })
}

func (a *app) templateList(st *settingsState) {
	ui.Row().Style(settingRow).Children(func() {
		ui.TextInput(st.tplQuery).Placeholder("搜索模板").Search().Label("搜索模板").Style(s.Grow(1))
		ui.Segmented(st.tplFilter, "全部", "内置", "自定义").Label("筛选")
	})
	shown := ui.NewMemoFunc(func() []template {
		ts := filterTemplates(allTemplates(a.templatesSig(st).Get()), st.tplQuery.Get())
		switch st.tplFilter.Get() {
		case 1:
			ts = slices.DeleteFunc(ts, func(t template) bool { return !t.Builtin })
		case 2:
			ts = slices.DeleteFunc(ts, func(t template) bool { return t.Builtin })
		}
		return ts
	}, slices.Equal)
	ui.For(shown, func(t template) string { return t.ID }, func(t template) {
		ui.Row().Style(cardStyle, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Column().Style(rowLabel).Children(func() {
				ui.Text(t.Name).Style(s.FontWeight(s.Bold))
				ui.Text(t.Description).Style(caption, s.SingleLine(true))
			})
			kind := "自定义"
			if t.Builtin {
				kind = "内置"
			}
			ui.Text(kind).Style(badge)
			ui.Text(a.templateProviderName(t)).Style(caption)
			ui.Button("编辑").Label("编辑 " + t.Name).Style(smallButton).OnClick(func() { st.editTemplate(a, t.ID) })
		})
	})
	ui.Show(func() bool { return len(shown.Get()) == 0 }, func() { ui.Text("没有找到模板").Style(caption) })
}

// templatesSig is the user's templates as a signal of the window, kept in
// line with the config by the editor.
func (a *app) templatesSig(st *settingsState) *ui.Signal[[]template] {
	if st.custom == nil {
		st.custom = ui.NewSignalFunc(a.cfg.Templates, slices.Equal)
	}
	return st.custom
}

func (a *app) templateProviderName(t template) string {
	if t.Provider == "" {
		return followDefault
	}
	if p, ok := a.cfg.provider(t.Provider); ok && p.ID == t.Provider {
		return p.label()
	}
	return followDefault
}

// editTemplate opens the editor on template id, or a new one.
func (st *settingsState) editTemplate(a *app, id string) {
	st.tab.Set(tabTemplates)
	st.tStatus.Set("")
	st.tryOutput.Set("")
	t := template{}
	if id != newTemplateID {
		ts := allTemplates(a.cfg.Templates)
		i := slices.IndexFunc(ts, func(t template) bool { return t.ID == id })
		if i < 0 {
			id = newTemplateID
		} else {
			t = ts[i]
		}
	}
	st.tplEditing.Set(id)
	st.tName.Set(t.Name)
	st.tDesc.Set(t.Description)
	st.tPrompt.Set(t.Prompt)
	st.tBuiltin.Set(t.Builtin)
	st.tProv.Set(followDefault)
	if p, ok := a.cfg.provider(t.Provider); ok && t.Provider != "" && p.ID == t.Provider {
		st.tProv.Set(p.Name)
	}
}

func (a *app) templateEditor(st *settingsState) {
	provNames := func() []string {
		ns := []string{followDefault}
		for _, p := range a.cfg.Providers {
			ns = append(ns, p.Name)
		}
		return ns
	}
	ui.Row().Style(settingRow).Children(func() {
		ui.Button("← 返回模板列表").Style(linkButton).OnClick(func() { st.tplEditing.Set("") })
		ui.Text(func() string {
			switch {
			case st.tplEditing.Get() == newTemplateID:
				return "新建模板"
			case st.tBuiltin.Get():
				return "内置模板 · " + st.tName.Get() + "（只读，可复制为自定义）"
			}
			return "编辑模板 · " + st.tName.Get()
		}).Style(caption, s.Grow(1))
	})
	ui.Column().Style(group).Children(func() {
		ui.Text("用 AI 帮我写").Style(sectionTitle)
		ui.Row().Style(settingRow).Children(func() {
			ui.TextInput(st.aiAsk).Placeholder("例如：翻译 API 文档，保留代码和 JSON 字段名不翻译，中文语气自然简洁").
				OnSubmit(func() { a.draftTemplate(st) }).Label("描述你的需求").Style(s.Grow(1))
			ui.PrimaryButton(func() string {
				if st.aiBusy.Get() {
					return "生成中…"
				}
				return "生成模板草稿"
			}).Style(smallButton).Disabled(st.aiBusy).OnClick(func() { a.draftTemplate(st) })
		})
	})
	ui.Column().Style(group).Children(func() {
		labeled("模板名称", func() {
			ui.TextInput(st.tName).Placeholder("模板名称").Label("模板名称").ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		labeled("说明", func() {
			ui.TextInput(st.tDesc).Placeholder("一句话说明").Label("说明").ReadOnly(st.tBuiltin).Style(fieldStyle)
		})
		settingRowView("使用的模型", "", func() { ui.Select(st.tProv, provNames).Label("使用的模型").Disabled(st.tBuiltin) })
		ui.Row().Style(settingRow).Children(func() {
			ui.Text("提示词正文").Style(s.Grow(1))
			ui.Text("插入变量：").Style(caption)
			for _, v := range templateVars {
				ui.Button("+ " + v).Style(linkButton).Disabled(st.tBuiltin).OnClick(func() { st.insertVar(v) })
			}
		})
		st.tPromptEl = ui.TextArea(st.tPrompt).Lines(6, 14).ReadOnly(st.tBuiltin).
			Placeholder("例如：请将以下内容翻译为 {{target_lang}}，保留所有代码块：\n\n{{text}}")
		st.tPromptEl.Label("提示词正文").Style(fieldStyle, s.FontSize(13))
		ui.Text("{{text}} 是要处理的文字，{{target_lang}} 是面板里选的目标语言。没有写 {{text}} 时，提示词作为指令，文字单独发送。").Style(caption)
	})
	ui.Column().Style(group).Children(func() {
		ui.Text("试运行").Style(sectionTitle)
		ui.TextArea(st.tryInput).Lines(2, 5).Placeholder("测试输入").Label("测试输入").Style(fieldStyle)
		ui.Row().Style(settingRow).Children(func() {
			ui.Text(st.tStatus).Style(statusText, s.Grow(1))
			ui.Button(func() string {
				if st.tryBusy.Get() {
					return "运行中…"
				}
				return "试运行"
			}).Style(smallButton).Disabled(st.tryBusy).OnClick(func() { a.tryTemplate(st) })
		})
		ui.Show(func() bool { return st.tryOutput.Get() != "" }, func() {
			ui.Text(st.tryOutput).Selectable().Style(s.Padding(8), s.Radius(8), s.Background(s.Palette.Background), s.Width(s.Fill))
		})
	})
	ui.Row().Style(settingRow).Children(func() {
		ui.Spacer()
		ui.Show(st.tBuiltin, func() {
			ui.PrimaryButton("复制为自定义").OnClick(func() { a.copyTemplate(st) })
		}, func() {
			ui.Show(func() bool { return st.tplEditing.Get() != newTemplateID }, func() {
				ui.Button("删除模板").OnClick(func() { a.deleteTemplate(st) })
			})
			ui.PrimaryButton("✓ 保存模板").OnClick(func() { a.saveTemplate(st) })
		})
	})
}

func (st *settingsState) insertVar(v string) {
	if st.tPromptEl == nil {
		st.tPrompt.Update(func(p string) string { return p + v })
		return
	}
	start, end := st.tPromptEl.TextSelection()
	st.tPromptEl.ReplaceText(start, end, v)
}

// formTemplate returns the template the editor shows.
func (a *app) formTemplate(st *settingsState) template {
	t := template{
		ID: st.tplEditing.Peek(), Name: strings.TrimSpace(st.tName.Peek()), Description: strings.TrimSpace(st.tDesc.Peek()),
		Prompt: strings.TrimSpace(st.tPrompt.Peek()),
	}
	if i := slices.IndexFunc(a.cfg.Providers, func(p provider) bool { return p.Name == st.tProv.Peek() }); i >= 0 {
		t.Provider = a.cfg.Providers[i].ID
	}
	return t
}

func (a *app) saveTemplate(st *settingsState) {
	t := a.formTemplate(st)
	switch {
	case t.Name == "":
		st.tStatus.Set("请填写模板名称")
		return
	case t.Prompt == "":
		st.tStatus.Set("请填写提示词正文")
		return
	}
	if t.ID == newTemplateID {
		t.ID = "custom." + strconv.FormatInt(time.Now().UnixNano(), 36)
	}
	a.updateConfig(func(c *config) {
		if i := slices.IndexFunc(c.Templates, func(x template) bool { return x.ID == t.ID }); i >= 0 {
			c.Templates[i] = t
		} else {
			c.Templates = append(c.Templates, t)
		}
	})
	a.templatesSig(st).Set(a.cfg.Templates)
	st.tplEditing.Set(t.ID)
	st.tStatus.Set("已保存，面板里按 ⌘4 使用")
}

func (a *app) deleteTemplate(st *settingsState) {
	id := st.tplEditing.Peek()
	a.updateConfig(func(c *config) {
		c.Templates = slices.DeleteFunc(c.Templates, func(x template) bool { return x.ID == id })
	})
	a.templatesSig(st).Set(a.cfg.Templates)
	st.tplEditing.Set("")
}

func (a *app) copyTemplate(st *settingsState) {
	name := st.tName.Peek()
	st.tplEditing.Set(newTemplateID)
	st.tBuiltin.Set(false)
	st.tName.Set(name + "（副本）")
	st.tStatus.Set("修改后保存为你的模板")
}

// draftTemplate asks a model to write the template described.
func (a *app) draftTemplate(st *settingsState) {
	ask := strings.TrimSpace(st.aiAsk.Peek())
	if ask == "" || st.aiBusy.Peek() {
		st.tStatus.Set("先描述一下模板要做什么")
		return
	}
	st.aiBusy.Set(true)
	st.tStatus.Set("AI 正在写模板…")
	post := st.post
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		var b strings.Builder
		req, err := a.request(ctx, a.cfg.TemplateProvider)
		if err == nil {
			req.System, req.User = templateDraftPrompt, ask
			err = a.stream(ctx, req, func(d string) { b.WriteString(d) })
		}
		var t template
		if err == nil {
			t, err = parseTemplateDraft(b.String())
		}
		post(func() {
			st.aiBusy.Set(false)
			if err != nil {
				st.tStatus.Set(err.Error())
				return
			}
			if st.tBuiltin.Peek() {
				st.tplEditing.Set(newTemplateID)
				st.tBuiltin.Set(false)
			}
			st.tName.Set(t.Name)
			st.tDesc.Set(t.Description)
			st.tPrompt.Set(t.Prompt)
			st.tStatus.Set("草稿已填入，可以先试运行再保存")
		})
	}()
}

// tryTemplate runs the template of the editor on the test input.
func (a *app) tryTemplate(st *settingsState) {
	t := a.formTemplate(st)
	in := strings.TrimSpace(st.tryInput.Peek())
	switch {
	case t.Prompt == "":
		st.tStatus.Set("请填写提示词正文")
		return
	case in == "":
		st.tStatus.Set("请填写测试输入")
		return
	}
	pid := t.Provider
	if pid == "" {
		pid = a.cfg.TextProvider
	}
	st.tryBusy.Set(true)
	st.tryOutput.Set("")
	st.tStatus.Set("运行中…")
	post := st.post
	system, user := t.render(in, a.cfg.TargetLang)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		req, err := a.request(ctx, pid)
		if err == nil {
			req.System, req.User = system, user
			err = a.stream(ctx, req, func(d string) { post(func() { st.tryOutput.Update(func(o string) string { return o + d }) }) })
		}
		post(func() {
			st.tryBusy.Set(false)
			if err != nil {
				st.tStatus.Set(err.Error())
			} else {
				st.tStatus.Set("试运行完成")
			}
		})
	}()
}
