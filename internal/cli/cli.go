package cli

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	core "github.com/ayuilos/myaoi/internal/core"
	"github.com/ayuilos/myaoi/internal/ipc"
)

// IsSubcommand reports whether arg is a recognized Myaoi CLI/MCP subcommand.
// Unknown arguments (such as macOS Finder's -psn_* flags) return false so the
// GUI shell launches normally.
func IsSubcommand(arg string) bool {
	switch arg {
	case "cli", "mcp", "status", "blocks", "translate", "rewrite", "ocr", "tts", "flow", "flows", "history", "layout", "theme", "desktop", "version", "help", "-h", "--help":
		return true
	default:
		return false
	}
}

// Run executes a CLI command and returns a POSIX exit code.
func Run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer, version string) int {
	if len(args) > 0 && args[0] == "cli" {
		args = args[1:]
	}
	if len(args) == 0 {
		printHelp(stdout)
		return 0
	}
	cmd := args[0]
	rest := args[1:]

	var err error
	switch cmd {
	case "help", "-h", "--help":
		printHelp(stdout)
		return 0
	case "version":
		fmt.Fprintf(stdout, "myaoi %s\n", version)
		return 0
	case "status":
		err = cmdStatus(ctx, rest, stdout, stderr)
	case "blocks":
		err = cmdBlocks(ctx, rest, stdout, stderr)
	case "translate":
		err = cmdTranslate(ctx, rest, stdin, stdout, stderr)
	case "rewrite":
		err = cmdRewrite(ctx, rest, stdin, stdout, stderr)
	case "ocr":
		err = cmdOCR(ctx, rest, stdout, stderr)
	case "tts":
		err = cmdTTS(ctx, rest, stdin, stdout, stderr)
	case "flows":
		err = cmdFlowList(ctx, rest, stdout, stderr)
	case "flow":
		err = cmdFlow(ctx, rest, stdin, stdout, stderr)
	case "history":
		err = cmdHistory(ctx, rest, stdout, stderr)
	case "layout":
		err = cmdLayout(ctx, rest, stdin, stdout, stderr)
	case "theme":
		err = cmdTheme(ctx, rest, stdin, stdout, stderr)
	case "desktop":
		err = cmdDesktop(ctx, rest, stdin, stdout, stderr)
	default:
		fmt.Fprintf(stderr, "未知子命令：%s\n\n", cmd)
		printHelp(stderr)
		return 2
	}
	if err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		fmt.Fprintln(stderr, "错误："+err.Error())
		return 1
	}
	return 0
}

func printHelp(w io.Writer) {
	fmt.Fprint(w, `myaoi — 喵译本机 CLI（通过 Unix Socket 连接运行中的喵译 Workspace）

用法:
  myaoi cli status [--socket path] [--json]
  myaoi cli blocks [--socket path] [--json]
  myaoi cli translate [--to lang] [--provider id] [--stream] [--json] [text|-]
  myaoi cli rewrite [--style index | --instruction text] [--provider id] [--json] [text|-]
  myaoi cli ocr [--json] <image.png>
  myaoi cli tts [--engine system|ai] [--provider id] [--model id] [--voice name] [--rate 1.0] [--format mp3|wav] [--out file] [--stop] [--json] [text|-]
  myaoi cli flow list [--json]
  myaoi cli flow run (<flow-id> | --file <flow.json|->) [--to lang] [--image png] [--stream] [--json] [text|-]
  myaoi cli flow draft [--from id|file.json] [--save] [--json] <自然语言描述>
  myaoi cli flow validate [file.json|-]
  myaoi cli flow save [file.json|-]
  myaoi cli flow delete <flow-id>
  myaoi cli history [list] [--query text] [--filter kind] [--app name] [--app-id id] [--limit 20] [--markdown] [--json]
  myaoi cli layout show [--json]
  myaoi cli layout set [--target-lang lang] [--add-lang lang] [--remove-lang lang] [--ocr-flow id] [--panel-shortcut-flow id|default] [--ocr-shortcut-flow id|default] [--pin-flow id [--slot-name name] [--input kind]] [--unpin-slot slot-id] [--slots-file file.json|-] [--json]
  myaoi cli theme list|show [--json]
  myaoi cli theme set [--mode light|dark|system] [--preset id] [--accent "#RRGGBB"] [--glass frosted|clear|solid|acrylic|mica] [--frost clear|balanced|dense] [--opacity 0.75..1.0] [--radius 4|8|12] [--density compact|standard|roomy] [--font sans|serif|mono|<family>] [--font-size 14|16|18] [--panel-width compact|standard|wide] [--motion silk|minimal|off] [--tray template|color] [--json]
  myaoi cli theme draft [--apply] [--save "名称"] [--json] <自然语言描述>
  myaoi cli theme save [--activate] [--json] [theme.json|-]
  myaoi cli theme delete <custom-id> [--json]
  myaoi cli desktop open [--flow id] [--slot id] [--to lang] [--run] [--json] [text|-]
  myaoi cli desktop capture [--flow id] [--run-flow] [--show-panel] [--to lang] [--json]
  myaoi mcp [--socket path]
`)
}

func newFlagSet(name string, stderr io.Writer) (*flag.FlagSet, *string, *bool) {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	sock := fs.String("socket", "", "Unix socket 路径（默认 $MYAOI_SOCK 或用户数据目录 myaoi.sock）")
	asJSON := fs.Bool("json", false, "以 JSON 格式输出结果")
	return fs, sock, asJSON
}

type boolFlag interface {
	IsBoolFlag() bool
}

// parseFlags parses flags even when interspersed after positional arguments
// (e.g. `myaoi cli flow run builtin.parallel_summary --json`), stopping flag
// scanning at `--`.
func parseFlags(fs *flag.FlagSet, args []string) error {
	var flagsPart, posPart []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			posPart = append(posPart, args[i+1:]...)
			break
		}
		if len(a) > 1 && a[0] == '-' {
			flagsPart = append(flagsPart, a)
			trimmed := strings.TrimLeft(a, "-")
			if trimmed != "" && !strings.Contains(trimmed, "=") {
				if f := fs.Lookup(trimmed); f != nil {
					bf, isBool := f.Value.(boolFlag)
					if (!isBool || !bf.IsBoolFlag()) && i+1 < len(args) {
						i++
						flagsPart = append(flagsPart, args[i])
					}
				}
			}
			continue
		}
		posPart = append(posPart, a)
	}
	reordered := make([]string, 0, len(flagsPart)+1+len(posPart))
	reordered = append(reordered, flagsPart...)
	reordered = append(reordered, "--")
	reordered = append(reordered, posPart...)
	return fs.Parse(reordered)
}

func writeJSONOut(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func readTextArgOrStdin(args []string, stdin io.Reader) (string, error) {
	if len(args) > 0 && args[0] != "-" {
		return strings.Join(args, " "), nil
	}
	data, err := io.ReadAll(stdin)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func readJSONArgOrStdin(args []string, stdin io.Reader) ([]byte, error) {
	if len(args) > 0 && args[0] != "-" {
		return os.ReadFile(args[0])
	}
	return io.ReadAll(stdin)
}

func cmdStatus(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("status", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	st, err := client.Status(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, st)
	}
	engineDesc := st.OCREngine
	if st.OCREngine == "ai" && st.OCRProvider != "" {
		if st.OCRModel != "" {
			engineDesc = fmt.Sprintf("ai (%s/%s)", st.OCRProvider, st.OCRModel)
		} else {
			engineDesc = fmt.Sprintf("ai (%s)", st.OCRProvider)
		}
	}
	fmt.Fprintf(stdout, "目标语言: %s\n识别引擎: %s\n默认截图流: %s\n可用流水线: %d  安全模块: %d\n", st.TargetLang, engineDesc, st.OCRFlowID, st.FlowCount, st.BlockCount)
	for _, p := range st.Providers {
		mark := "未授权外部调用"
		if p.ExternalAllowed {
			mark = "已授权外部调用"
		}
		fmt.Fprintf(stdout, "- %s (%s, model=%s, %s)\n", p.Name, p.ID, p.Model, mark)
	}
	return nil
}

func cmdBlocks(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("blocks", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	blocks, err := client.Blocks(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, blocks)
	}
	for _, b := range blocks {
		fmt.Fprintf(stdout, "%-10s %s (%s -> %s)  %s\n", b.Kind, b.Title, b.Input, b.Output, b.Description)
	}
	return nil
}

func cmdTranslate(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("translate", stderr)
	to := fs.String("to", "", "目标语言")
	providerID := fs.String("provider", "", "指定服务商 ID")
	stream := fs.Bool("stream", false, "流式输出")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	text, err := readTextArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("请通过参数或标准输入提供待翻译文本")
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	req := ipc.TranslateReq{Text: text, TargetLang: *to, ProviderID: *providerID}
	if *stream && !*asJSON {
		_, err := client.Translate(ctx, req, func(delta string) {
			_, _ = io.WriteString(stdout, delta)
		})
		if err == nil {
			_, _ = io.WriteString(stdout, "\n")
		}
		return err
	}
	res, err := client.Translate(ctx, req, nil)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, res)
	}
	fmt.Fprintln(stdout, res.Text)
	return nil
}

func cmdRewrite(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("rewrite", stderr)
	styleIdx := fs.Int("style", 0, "内置重排风格序号")
	instruction := fs.String("instruction", "", "自定义改写指令")
	providerID := fs.String("provider", "", "指定服务商 ID")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	text, err := readTextArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("请通过参数或标准输入提供待重排文本")
	}
	idx := *styleIdx
	if strings.TrimSpace(*instruction) != "" {
		idx = len(core.RewriteStyles)
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	res, err := client.Rewrite(ctx, ipc.RewriteReq{
		Text:              text,
		StyleIndex:        idx,
		CustomInstruction: *instruction,
		ProviderID:        *providerID,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, res)
	}
	fmt.Fprintln(stdout, res.Text)
	return nil
}

func cmdOCR(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("ocr", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("请指定 PNG 图片路径：myaoi cli ocr <image.png>")
	}
	png, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	text, err := client.RecognizeImage(ctx, png)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, ipc.OCRResp{Text: text})
	}
	fmt.Fprintln(stdout, text)
	return nil
}

func cmdFlow(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("请指定子操作：list | run | draft | validate | save | delete")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return cmdFlowList(ctx, rest, stdout, stderr)
	case "run":
		return cmdFlowRun(ctx, rest, stdin, stdout, stderr)
	case "draft":
		return cmdFlowDraft(ctx, rest, stdout, stderr)
	case "validate":
		return cmdFlowValidate(ctx, rest, stdin, stdout, stderr)
	case "save":
		return cmdFlowSave(ctx, rest, stdin, stdout, stderr)
	case "delete", "rm":
		return cmdFlowDelete(ctx, rest, stdout, stderr)
	default:
		return fmt.Errorf("未知 flow 子操作：%s", sub)
	}
}

func cmdFlowList(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow list", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	flows, err := client.Flows(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, flows)
	}
	for _, f := range flows {
		kind := "custom"
		if f.Builtin {
			kind = "builtin"
		}
		fmt.Fprintf(stdout, "%-26s %-6s %-7s %s\n", f.ID, f.Input, kind, f.Name)
	}
	return nil
}

func cmdFlowRun(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow run", stderr)
	to := fs.String("to", "", "目标语言")
	imagePath := fs.String("image", "", "输入图片路径（PNG）")
	flowFile := fs.String("file", "", "直接试跑未保存的流水线 JSON 文件（或 - 从标准输入读取）")
	stream := fs.Bool("stream", false, "流式输出事件")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	pos := fs.Args()
	var imgB64 string
	if *imagePath != "" {
		png, err := os.ReadFile(*imagePath)
		if err != nil {
			return err
		}
		imgB64 = base64.StdEncoding.EncodeToString(png)
	}

	var (
		flowID     string
		inlineFlow *core.Flow
		text       string
	)
	if file := strings.TrimSpace(*flowFile); file != "" {
		var (
			data []byte
			err  error
		)
		if file == "-" {
			if len(pos) > 0 && pos[0] == "-" {
				return errors.New("不能同时从标准输入读取 --file 流水线 JSON 和待处理文本")
			}
			data, err = io.ReadAll(stdin)
		} else {
			data, err = os.ReadFile(file)
		}
		if err != nil {
			return err
		}
		var parsed core.Flow
		if err := json.Unmarshal(data, &parsed); err != nil {
			return fmt.Errorf("无效的流水线 JSON：%w", err)
		}
		inlineFlow = &parsed
		if len(pos) > 0 {
			t, err := readTextArgOrStdin(pos, stdin)
			if err != nil {
				return err
			}
			text = t
		} else if *imagePath == "" && file != "-" {
			t, err := readTextArgOrStdin(nil, stdin)
			if err != nil {
				return err
			}
			text = t
		}
	} else {
		if len(pos) < 1 {
			return errors.New("请指定流水线 ID 或 --file：myaoi cli flow run (<flow-id> | --file <flow.json>) [text|-]")
		}
		flowID = pos[0]
		if len(pos) > 1 {
			t, err := readTextArgOrStdin(pos[1:], stdin)
			if err != nil {
				return err
			}
			text = t
		} else if *imagePath == "" {
			t, err := readTextArgOrStdin(nil, stdin)
			if err != nil {
				return err
			}
			text = t
		}
	}

	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	req := ipc.RunFlowReq{FlowID: flowID, Inline: inlineFlow, Text: text, ImageBase64: imgB64, TargetLang: *to}
	if *stream {
		res, err := client.RunFlow(ctx, req, func(ev ipc.FlowEventJSON) {
			if *asJSON {
				_ = json.NewEncoder(stdout).Encode(ev)
			} else if ev.Kind == core.EventStepDelta {
				_, _ = io.WriteString(stdout, ev.Delta)
			}
		})
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSONOut(stdout, res)
		}
		if len(res.Branches) > 1 {
			_, _ = io.WriteString(stdout, "\n")
		} else {
			_, _ = io.WriteString(stdout, "\n")
		}
		return nil
	}

	res, err := client.RunFlow(ctx, req, nil)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, res)
	}
	if len(res.Branches) > 1 {
		for i, b := range res.Branches {
			if i > 0 {
				fmt.Fprintln(stdout)
			}
			fmt.Fprintf(stdout, "## %s\n", b.StepName)
			if b.Error != "" {
				fmt.Fprintf(stdout, "错误：%s\n", b.Error)
			} else {
				fmt.Fprintln(stdout, b.Output)
			}
		}
		return nil
	}
	fmt.Fprintln(stdout, res.FinalText)
	return nil
}

func cmdFlowDraft(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow draft", stderr)
	from := fs.String("from", "", "基于已有流水线 ID 或 JSON 文件增量修改")
	save := fs.Bool("save", false, "生成后自动保存")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	ask := strings.TrimSpace(strings.Join(fs.Args(), " "))
	if ask == "" {
		return errors.New("请提供自然语言编排需求")
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	var current *core.Flow
	if v := strings.TrimSpace(*from); v != "" {
		if data, err := os.ReadFile(v); err == nil {
			var f core.Flow
			if err := json.Unmarshal(data, &f); err != nil {
				return fmt.Errorf("解析 %s 失败：%w", v, err)
			}
			current = &f
		} else {
			flows, err := client.Flows(ctx)
			if err != nil {
				return err
			}
			i := slices.IndexFunc(flows, func(f core.Flow) bool { return f.ID == v })
			if i < 0 {
				return fmt.Errorf("未找到流水线 %q", v)
			}
			f := flows[i]
			current = &f
		}
	}
	draft, err := client.DraftFlow(ctx, ask, current)
	if err != nil {
		return err
	}
	if *save {
		draft, err = client.SaveFlow(ctx, draft)
		if err != nil {
			return err
		}
	}
	if *asJSON {
		return writeJSONOut(stdout, draft)
	}
	return writeJSONOut(stdout, draft)
}

func cmdFlowValidate(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow validate", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	data, err := readJSONArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	var f core.Flow
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("无效的流水线 JSON：%w", err)
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	if err := client.ValidateFlow(ctx, f); err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, map[string]any{"valid": true})
	}
	fmt.Fprintln(stdout, "校验通过")
	return nil
}

func cmdFlowSave(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow save", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	data, err := readJSONArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	var f core.Flow
	if err := json.Unmarshal(data, &f); err != nil {
		return fmt.Errorf("无效的流水线 JSON：%w", err)
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	saved, err := client.SaveFlow(ctx, f)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, saved)
	}
	fmt.Fprintf(stdout, "已保存流水线：%s (%s)\n", saved.Name, saved.ID)
	return nil
}

func cmdFlowDelete(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("flow delete", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() < 1 {
		return errors.New("请指定要删除的流水线 ID")
	}
	id := fs.Arg(0)
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	if err := client.DeleteFlow(ctx, id); err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, map[string]any{"deleted": id})
	}
	fmt.Fprintf(stdout, "已删除流水线：%s\n", id)
	return nil
}

func cmdHistory(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) > 0 && (args[0] == "list" || args[0] == "ls") {
		args = args[1:]
	}
	fs, sock, asJSON := newFlagSet("history", stderr)
	query := fs.String("query", "", "关键词搜索")
	filter := fs.String("filter", "", "类型筛选：all | starred | translate_rewrite | ocr | flow | system_external")
	appName := fs.String("app", "", "按来源应用名称筛选")
	appID := fs.String("app-id", "", "按来源应用 Bundle ID 筛选")
	limit := fs.Int("limit", 20, "返回条数上限")
	markdown := fs.Bool("markdown", false, "以 Markdown 笔记格式导出")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	resp, err := client.History(ctx, core.HistoryQuery{
		Text:    *query,
		Filter:  *filter,
		AppName: *appName,
		AppID:   *appID,
		Limit:   *limit,
	}, *markdown)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, resp)
	}
	if *markdown {
		fmt.Fprint(stdout, resp.Markdown)
		return nil
	}
	if len(resp.Entries) == 0 {
		fmt.Fprintln(stdout, "没有匹配的历史记录")
		return nil
	}
	for _, e := range resp.Entries {
		star := " "
		if e.Starred {
			star = "★"
		}
		preview := strings.ReplaceAll(strings.TrimSpace(e.OutputText), "\n", " ")
		if preview == "" {
			preview = strings.ReplaceAll(strings.TrimSpace(e.InputText), "\n", " ")
		}
		if r := []rune(preview); len(r) > 60 {
			preview = string(r[:60]) + "…"
		}
		fmt.Fprintf(stdout, "[%s] %s  %-10s  %s  %s\n", star, e.CreatedAt.Local().Format("2006-01-02 15:04"), e.Kind, e.Title, preview)
	}
	return nil
}

func cmdLayout(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("请指定子操作：show | set")
	}
	switch args[0] {
	case "show", "get":
		return cmdLayoutShow(ctx, args[1:], stdout, stderr)
	case "set", "update":
		return cmdLayoutSet(ctx, args[1:], stdin, stdout, stderr)
	default:
		return fmt.Errorf("未知 layout 子操作：%s", args[0])
	}
}

func cmdLayoutShow(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("layout show", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	layout, err := client.GetLayout(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, layout)
	}
	fmt.Fprintf(stdout, "默认目标语言: %s\n默认截图流: %s\n面板快捷键目标流: %s\n截图快捷键目标流: %s\n",
		layout.TargetLang, layout.OCRFlowID, layout.PanelShortcutFlowID, layout.OCRShortcutFlowID)
	if len(layout.CustomTargetLanguages) > 0 {
		fmt.Fprintf(stdout, "自定义目标语言: %s\n", strings.Join(layout.CustomTargetLanguages, ", "))
	}
	fmt.Fprintf(stdout, "主面板功能区 (%d):\n", len(layout.PanelSlots))
	for i, sl := range layout.PanelSlots {
		fmt.Fprintf(stdout, "  %d. %-18s kind=%-7s flow=%-24s input=%s\n", i+1, sl.ID, sl.Kind, sl.FlowID, sl.InputSource.Kind)
	}
	return nil
}

func cmdLayoutSet(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("layout set", stderr)
	targetLang := fs.String("target-lang", "", "设置默认目标语言")
	addLang := fs.String("add-lang", "", "新增自定义目标语言")
	removeLang := fs.String("remove-lang", "", "移除自定义目标语言")
	ocrFlow := fs.String("ocr-flow", "", "设置默认截图识别流水线 ID")
	panelShortcutFlow := fs.String("panel-shortcut-flow", "", "设置面板快捷键绑定流 ID（填 default 恢复默认）")
	ocrShortcutFlow := fs.String("ocr-shortcut-flow", "", "设置截图快捷键绑定流 ID（填 default 恢复默认）")
	pinFlow := fs.String("pin-flow", "", "将指定流水线固定到主面板顶栏标签页")
	slotName := fs.String("slot-name", "", "配合 --pin-flow 使用的自定义标签名")
	inputKind := fs.String("input", "", "配合 --pin-flow 使用的输入源（shared|isolated|selection|clipboard|screenshot）")
	unpinSlot := fs.String("unpin-slot", "", "从主面板顶栏移除指定槽位 ID")
	slotsFile := fs.String("slots-file", "", "从 JSON 文件（或 -）全量替换主面板功能区")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	var req core.ExternalLayoutUpdate
	changed := false

	needCurrent := strings.TrimSpace(*addLang) != "" || strings.TrimSpace(*removeLang) != "" || strings.TrimSpace(*pinFlow) != "" || strings.TrimSpace(*unpinSlot) != ""
	var cur core.ExternalLayout
	if needCurrent {
		var err error
		cur, err = client.GetLayout(ctx)
		if err != nil {
			return err
		}
	}

	if strings.TrimSpace(*addLang) != "" || strings.TrimSpace(*removeLang) != "" {
		langs := append([]string(nil), cur.CustomTargetLanguages...)
		if al := strings.TrimSpace(*addLang); al != "" {
			langs = append(langs, al)
		}
		if rl := strings.TrimSpace(*removeLang); rl != "" {
			langs = slices.DeleteFunc(langs, func(x string) bool { return strings.EqualFold(x, rl) })
		}
		req.CustomTargetLanguages = &langs
		changed = true
	}
	if tl := strings.TrimSpace(*targetLang); tl != "" {
		req.TargetLang = &tl
		changed = true
	}
	if of := strings.TrimSpace(*ocrFlow); of != "" {
		req.OCRFlowID = &of
		changed = true
	}
	if pf := strings.TrimSpace(*panelShortcutFlow); pf != "" {
		if pf == "default" {
			pf = ""
		}
		req.PanelShortcutFlowID = &pf
		changed = true
	}
	if sf := strings.TrimSpace(*ocrShortcutFlow); sf != "" {
		if sf == "default" {
			sf = ""
		}
		req.OCRShortcutFlowID = &sf
		changed = true
	}
	if sf := strings.TrimSpace(*slotsFile); sf != "" {
		var (
			data []byte
			err  error
		)
		if sf == "-" {
			data, err = io.ReadAll(stdin)
		} else {
			data, err = os.ReadFile(sf)
		}
		if err != nil {
			return err
		}
		var slots []core.PanelSlot
		if err := json.Unmarshal(data, &slots); err != nil {
			return fmt.Errorf("无效的功能区 JSON：%w", err)
		}
		req.PanelSlots = &slots
		changed = true
	} else if strings.TrimSpace(*pinFlow) != "" || strings.TrimSpace(*unpinSlot) != "" {
		slots := append([]core.PanelSlot(nil), cur.PanelSlots...)
		if uid := strings.TrimSpace(*unpinSlot); uid != "" {
			slots = slices.DeleteFunc(slots, func(sl core.PanelSlot) bool { return sl.ID == uid })
		}
		if pid := strings.TrimSpace(*pinFlow); pid != "" {
			inKind := core.InputSourceKind(strings.TrimSpace(*inputKind))
			allowSwap := false
			if inKind == "" {
				inKind = core.InputShared
				if fs, ferr := client.Flows(ctx); ferr == nil {
					if fi := slices.IndexFunc(fs, func(f core.Flow) bool { return f.ID == pid }); fi >= 0 && core.FlowIsImageInput(fs[fi]) {
						inKind = core.InputScreenshot
						allowSwap = true
					}
				}
			}
			if idx := slices.IndexFunc(slots, func(sl core.PanelSlot) bool { return sl.Kind == core.SlotKindFlow && sl.FlowID == pid }); idx >= 0 {
				if strings.TrimSpace(*slotName) != "" {
					slots[idx].Name = strings.TrimSpace(*slotName)
				}
				if strings.TrimSpace(*inputKind) != "" {
					slots[idx].InputSource = core.SlotInputSource{Kind: inKind}
				}
			} else {
				slots, _ = core.InsertPinnedPanelSlot(slots, core.PanelSlot{
					Name:         strings.TrimSpace(*slotName),
					Kind:         core.SlotKindFlow,
					FlowID:       pid,
					InputSource:  core.SlotInputSource{Kind: inKind},
					AllowOCRSwap: allowSwap,
				})
			}
		}
		req.PanelSlots = &slots
		changed = true
	}
	if !changed {
		return errors.New("请至少指定一个要修改的布局或语言参数")
	}

	updated, err := client.UpdateLayout(ctx, req)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, updated)
	}
	fmt.Fprintf(stdout, "已更新工作台布局（目标语言=%s，功能区=%d，默认截图流=%s）\n", updated.TargetLang, len(updated.PanelSlots), updated.OCRFlowID)
	return nil
}

func cmdDesktop(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return errors.New("请指定子操作：open | capture")
	}
	switch args[0] {
	case "open":
		return cmdDesktopOpen(ctx, args[1:], stdin, stdout, stderr)
	case "capture":
		return cmdDesktopCapture(ctx, args[1:], stdout, stderr)
	default:
		return fmt.Errorf("未知 desktop 子操作：%s", args[0])
	}
}

func cmdDesktopOpen(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("desktop open", stderr)
	flowID := fs.String("flow", "", "打开后激活指定流水线 ID")
	slotID := fs.String("slot", "", "打开后激活指定面板功能区 ID")
	to := fs.String("to", "", "设置本次目标语言")
	run := fs.Bool("run", false, "填入文本后立即在面板内执行")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	var text string
	pos := fs.Args()
	if len(pos) > 0 {
		t, err := readTextArgOrStdin(pos, stdin)
		if err != nil {
			return err
		}
		text = t
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	resp, err := client.DesktopOpen(ctx, ipc.DesktopOpenReq{
		Text:       text,
		FlowID:     *flowID,
		SlotID:     *slotID,
		TargetLang: *to,
		Run:        *run,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, resp)
	}
	fmt.Fprintf(stdout, "已唤起喵译主面板（slot=%s flow=%s）\n", resp.ActiveSlotID, resp.FlowID)
	return nil
}

func cmdDesktopCapture(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("desktop capture", stderr)
	flowID := fs.String("flow", "", "截图后运行的图像流水线 ID")
	runFlow := fs.Bool("run-flow", false, "截图后执行默认截图流水线（而非仅 OCR 识别）")
	showPanel := fs.Bool("show-panel", false, "完成后同时在主面板展示结果")
	to := fs.String("to", "", "目标语言")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	resp, err := client.DesktopCapture(ctx, ipc.DesktopCaptureReq{
		FlowID:     *flowID,
		RunFlow:    *runFlow,
		ShowPanel:  *showPanel,
		TargetLang: *to,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, resp)
	}
	if resp.Canceled {
		fmt.Fprintln(stdout, "已取消截图")
		return nil
	}
	if resp.FlowResult != nil {
		fmt.Fprintln(stdout, resp.FlowResult.FinalText)
		return nil
	}
	fmt.Fprintln(stdout, resp.OCRText)
	return nil
}

func cmdTheme(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return cmdThemeShow(ctx, nil, stdout, stderr)
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "list", "ls":
		return cmdThemeList(ctx, rest, stdout, stderr)
	case "show", "get":
		return cmdThemeShow(ctx, rest, stdout, stderr)
	case "set":
		return cmdThemeSet(ctx, rest, stdout, stderr)
	case "draft":
		return cmdThemeDraft(ctx, rest, stdin, stdout, stderr)
	case "save":
		return cmdThemeSave(ctx, rest, stdin, stdout, stderr)
	case "delete", "rm":
		return cmdThemeDelete(ctx, rest, stdout, stderr)
	default:
		if strings.HasPrefix(sub, "-") {
			return cmdThemeShow(ctx, args, stdout, stderr)
		}
		return fmt.Errorf("未知 theme 子命令：%s（支持 list / show / set / draft / save / delete）", sub)
	}
}

func cmdThemeList(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme list", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	st, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).GetTheme(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, map[string]any{
			"activePreset":  st.Preset,
			"customAccent":  st.CustomAccent,
			"builtinThemes": st.BuiltinThemes,
			"customThemes":  st.CustomThemes,
		})
	}
	fmt.Fprintln(stdout, "内置预置主题：")
	for _, t := range st.BuiltinThemes {
		mark := " "
		if st.Preset == t.ID {
			mark = "*"
		}
		fmt.Fprintf(stdout, " %s %-10s %s (%s / %s)\n", mark, t.ID, t.Name, t.Light.Accent, t.Dark.Accent)
	}
	if len(st.CustomThemes) > 0 {
		fmt.Fprintln(stdout, "自定义主题：")
		for _, t := range st.CustomThemes {
			mark := " "
			if st.Preset == t.ID {
				mark = "*"
			}
			fmt.Fprintf(stdout, " %s %-18s %s (%s / %s)\n", mark, t.ID, t.Name, t.Light.Accent, t.Dark.Accent)
		}
	}
	return nil
}

func cmdThemeShow(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme show", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	st, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).GetTheme(ctx)
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, st)
	}
	fmt.Fprintf(stdout, "主题：%s (%s) · 模式：%s\n", st.ActiveTheme.Name, st.Preset, st.Mode)
	if st.CustomAccent != "" {
		fmt.Fprintf(stdout, "自定义主色：%s\n", st.CustomAccent)
	}
	fmt.Fprintf(stdout, "毛玻璃：%s · 磨砂浓度：%s · 不透明度：%.0f%%\n", st.GlassMaterial, st.GlassFrost, st.WindowOpacity*100)
	fmt.Fprintf(stdout, "排版：字体=%s 字号=%dpx · 圆角=%dpx · 密度=%s · 面板宽度=%s\n", st.FontFamily, st.FontSizePx, st.CornerRadius, st.UIDensity, st.PanelWidthMode)
	fmt.Fprintf(stdout, "动效：%s · 托盘样式：%s\n", st.MotionStyle, st.TrayIconStyle)
	return nil
}

func cmdThemeSet(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme set", stderr)
	mode := fs.String("mode", "", "明暗模式：light | dark | system")
	preset := fs.String("preset", "", "预置或自定义主题 ID")
	accent := fs.String("accent", "", "自定义主色 #RRGGBB")
	glass := fs.String("glass", "", "窗口材质：frosted | clear | solid | acrylic | mica")
	frost := fs.String("frost", "", "卡片磨砂浓度：clear | balanced | dense")
	opacity := fs.Float64("opacity", -1, "窗口整体不透明度（0.75-1.00）")
	radius := fs.Int("radius", -1, "控件与卡片圆角（4 | 8 | 12）")
	density := fs.String("density", "", "界面密度：compact | standard | roomy")
	font := fs.String("font", "", "字体：sans | serif | mono | 本机字体名")
	fontSize := fs.String("font-size", "", "译文字号：14 | 16 | 18 | small | medium | large")
	panelWidth := fs.String("panel-width", "", "主面板宽度：compact | standard | wide")
	motion := fs.String("motion", "", "丝光动效：silk | minimal | off")
	tray := fs.String("tray", "", "macOS 托盘图标：template | color")
	if err := parseFlags(fs, args); err != nil {
		return err
	}

	visited := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })

	upd := core.AppearanceUpdate{}
	changed := false
	if strings.TrimSpace(*mode) != "" {
		idx, ok := core.ParseThemeMode(*mode)
		if !ok {
			return fmt.Errorf("无效明暗模式 %q（支持 light / dark / system）", *mode)
		}
		upd.Theme = &idx
		changed = true
	}
	if strings.TrimSpace(*preset) != "" {
		v := strings.TrimSpace(*preset)
		upd.ThemePreset = &v
		changed = true
	}
	if strings.TrimSpace(*accent) != "" {
		v := strings.TrimSpace(*accent)
		upd.CustomAccent = &v
		changed = true
	}
	if strings.TrimSpace(*glass) != "" {
		v := strings.TrimSpace(*glass)
		upd.GlassMaterial = &v
		changed = true
	}
	if strings.TrimSpace(*frost) != "" {
		v := strings.TrimSpace(*frost)
		upd.GlassFrost = &v
		changed = true
	}
	if visited["opacity"] {
		if *opacity <= 0 || *opacity > 100 {
			return fmt.Errorf("无效不透明度 %v（范围 0.75-1.00 或 75-100）", *opacity)
		}
		v := *opacity
		upd.WindowOpacity = &v
		changed = true
	}
	if visited["radius"] {
		if *radius <= 0 {
			return fmt.Errorf("无效圆角 %d（支持 4 / 8 / 12）", *radius)
		}
		v := *radius
		upd.CornerRadius = &v
		changed = true
	}
	if strings.TrimSpace(*density) != "" {
		v := strings.TrimSpace(*density)
		upd.UIDensity = &v
		changed = true
	}
	if strings.TrimSpace(*font) != "" {
		v := strings.TrimSpace(*font)
		upd.FontFamily = &v
		changed = true
	}
	if strings.TrimSpace(*fontSize) != "" {
		var fsIdx int
		switch strings.ToLower(strings.TrimSpace(*fontSize)) {
		case "0", "14", "small", "sm":
			fsIdx = 0
		case "1", "16", "medium", "md":
			fsIdx = 1
		case "2", "18", "large", "lg":
			fsIdx = 2
		default:
			return fmt.Errorf("无效字号 %q（支持 14 / 16 / 18）", *fontSize)
		}
		upd.FontSize = &fsIdx
		changed = true
	}
	if strings.TrimSpace(*panelWidth) != "" {
		v := strings.TrimSpace(*panelWidth)
		upd.PanelWidthMode = &v
		changed = true
	}
	if strings.TrimSpace(*motion) != "" {
		v := strings.TrimSpace(*motion)
		upd.MotionStyle = &v
		changed = true
	}
	if strings.TrimSpace(*tray) != "" {
		v := strings.TrimSpace(*tray)
		upd.TrayIconStyle = &v
		changed = true
	}
	if !changed {
		return errors.New("请至少指定一个要修改的主题或外观参数")
	}

	st, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).MutateTheme(ctx, ipc.ThemeMutateReq{Update: &upd})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, st)
	}
	fmt.Fprintf(stdout, "已更新主题：%s (%s) · 模式=%s · 材质=%s/%s · 不透明度=%.0f%%\n",
		st.ActiveTheme.Name, st.Preset, st.Mode, st.GlassMaterial, st.GlassFrost, st.WindowOpacity*100)
	return nil
}

func cmdThemeDraft(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme draft", stderr)
	apply := fs.Bool("apply", false, "生成后立即应用主题与材质建议")
	saveAs := fs.String("save", "", "生成后保存为指定名称的自定义主题")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	prompt, err := readTextArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	if strings.TrimSpace(prompt) == "" {
		return errors.New("请提供主题风格描述")
	}
	resp, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).DraftTheme(ctx, ipc.DraftThemeReq{
		Prompt: prompt,
		Apply:  *apply,
		SaveAs: *saveAs,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, resp)
	}
	fmt.Fprintf(stdout, "AI 主题草稿：%s（浅色主色 %s / 深色主色 %s）\n", resp.Draft.Name, resp.Draft.Theme.Light.Accent, resp.Draft.Theme.Dark.Accent)
	if resp.SavedID != "" {
		fmt.Fprintf(stdout, "已保存自定义主题 ID：%s\n", resp.SavedID)
	}
	if resp.Applied {
		fmt.Fprintln(stdout, "已立即应用到运行中的喵译窗口")
	}
	return nil
}

func cmdThemeSave(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme save", stderr)
	activate := fs.Bool("activate", false, "保存后立即切换到该主题")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	raw, err := readJSONArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	var ct core.CustomTheme
	if err := json.Unmarshal(raw, &ct); err != nil {
		return fmt.Errorf("解析主题 JSON 失败：%w", err)
	}
	st, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).MutateTheme(ctx, ipc.ThemeMutateReq{
		SaveTheme:     &ct,
		ActivateSaved: *activate,
	})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, st)
	}
	fmt.Fprintf(stdout, "已保存自定义主题：%s\n", ct.Name)
	return nil
}

func cmdThemeDelete(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("theme delete", stderr)
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return errors.New("请指定要删除的自定义主题 ID")
	}
	id := strings.TrimSpace(fs.Arg(0))
	st, err := ipc.NewClient(ipc.ResolveSocketPath(*sock)).MutateTheme(ctx, ipc.ThemeMutateReq{DeleteThemeID: id})
	if err != nil {
		return err
	}
	if *asJSON {
		return writeJSONOut(stdout, st)
	}
	fmt.Fprintf(stdout, "已删除自定义主题：%s（当前生效：%s）\n", id, st.Preset)
	return nil
}

func cmdTTS(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs, sock, asJSON := newFlagSet("tts", stderr)
	engine := fs.String("engine", "", "语音引擎：system | ai")
	providerID := fs.String("provider", "", "指定 AI 语音服务商 ID")
	model := fs.String("model", "", "指定 AI 语音模型")
	voice := fs.String("voice", "", "指定音色名称或 ID")
	rate := fs.Float64("rate", 0, "朗读语速（0.5..2.0）")
	format := fs.String("format", "", "导出音频格式（mp3|wav）")
	outPath := fs.String("out", "", "将 AI 合成音频导出到本地文件而不是直接播放")
	stop := fs.Bool("stop", false, "停止当前正在进行的语音朗读")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	client := ipc.NewClient(ipc.ResolveSocketPath(*sock))
	if *stop {
		resp, err := client.TTS(ctx, ipc.TTSReq{Stop: true})
		if err != nil {
			return err
		}
		if *asJSON {
			return writeJSONOut(stdout, resp)
		}
		fmt.Fprintln(stdout, "已停止朗读")
		return nil
	}
	text, err := readTextArgOrStdin(fs.Args(), stdin)
	if err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" {
		return errors.New("缺少要朗读的文本（可直接作为参数传入或通过 stdin 管道输入）")
	}
	outFile := strings.TrimSpace(*outPath)
	fmtName := strings.TrimSpace(*format)
	if outFile != "" && fmtName == "" {
		ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(outFile), "."))
		switch ext {
		case "mp3", "wav":
			fmtName = ext
		}
	}
	resp, err := client.TTS(ctx, ipc.TTSReq{
		Text:       text,
		Synthesize: outFile != "",
		Engine:     strings.TrimSpace(*engine),
		ProviderID: strings.TrimSpace(*providerID),
		Model:      strings.TrimSpace(*model),
		Voice:      strings.TrimSpace(*voice),
		Rate:       *rate,
		Format:     fmtName,
	})
	if err != nil {
		return err
	}
	if outFile != "" {
		raw, err := base64.StdEncoding.DecodeString(resp.AudioBase64)
		if err != nil {
			return fmt.Errorf("解码合成音频失败：%w", err)
		}
		if err := os.WriteFile(outFile, raw, 0o644); err != nil {
			return err
		}
		if *asJSON {
			return writeJSONOut(stdout, map[string]any{
				"outputPath": outFile,
				"bytes":      len(raw),
				"engine":     resp.Engine,
				"providerID": resp.ProviderID,
				"model":      resp.Model,
				"voice":      resp.Voice,
				"format":     resp.Format,
			})
		}
		fmt.Fprintf(stdout, "已导出音频：%s（%d 字节，%s/%s）\n", outFile, len(raw), resp.Model, resp.Format)
		return nil
	}
	if *asJSON {
		return writeJSONOut(stdout, resp)
	}
	fmt.Fprintf(stdout, "开始朗读（engine=%s）\n", resp.Engine)
	return nil
}
