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
	case "cli", "mcp", "status", "blocks", "translate", "rewrite", "ocr", "flow", "flows", "version", "help", "-h", "--help":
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
	case "flows":
		err = cmdFlowList(ctx, rest, stdout, stderr)
	case "flow":
		err = cmdFlow(ctx, rest, stdin, stdout, stderr)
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
  myaoi cli flow list [--json]
  myaoi cli flow run (<flow-id> | --file <flow.json|->) [--to lang] [--image png] [--stream] [--json] [text|-]
  myaoi cli flow draft [--from id|file.json] [--save] [--json] <自然语言描述>
  myaoi cli flow validate [file.json|-]
  myaoi cli flow save [file.json|-]
  myaoi cli flow delete <flow-id>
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
