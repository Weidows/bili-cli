package cli

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"

	"github.com/weidows/bili-cli/internal/biliapi"
)

const (
	groupAccount = "account"
	groupBrowse  = "browse"
	groupLibrary = "library"
	groupWrite   = "write"
	groupCreator = "creator"
	groupTools   = "tools"
)

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	app := newApp()
	root := newRootCommand(app)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	root.SetArgs(normalizeLegacyArgs(os.Args[1:]))
	if err := root.ExecuteContext(ctx); err != nil {
		if ctx.Err() != nil {
			err = biliapi.NewError(biliapi.KindNetwork, "已取消")
		}
		app.emitError(err)
		return 1
	}
	return 0
}

// normalizeLegacyArgs keeps the original Python CLI's "-st" shortcut working
// even though pflag only supports single-character shorthands.
func normalizeLegacyArgs(args []string) []string {
	hasVideo := false
	for _, a := range args {
		if a == "video" {
			hasVideo = true
			break
		}
	}
	if !hasVideo {
		return args
	}
	out := make([]string, len(args))
	copy(out, args)
	for i, a := range out {
		if a == "-st" {
			out[i] = "--subtitle-timeline"
		}
	}
	return out
}

func newRootCommand(a *App) *cobra.Command {
	root := &cobra.Command{
		Use:           "bili",
		Short:         "Bilibili 命令行工具",
		Long:          "bili —— 在终端浏览 Bilibili 视频、用户、收藏与动态，支持 AI Agent 友好的结构化输出。",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
		Args:          cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return cmd.Help()
		},
		PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
			a.Ctx = cmd.Context()
			return a.prepare()
		},
	}
	root.SetVersionTemplate("bili {{.Version}}\n")
	root.CompletionOptions.DisableDefaultCmd = true
	root.SetFlagErrorFunc(func(cmd *cobra.Command, err error) error {
		return biliapi.NewError(biliapi.KindInvalidInput, "%v", err)
	})

	root.AddGroup(
		&cobra.Group{ID: groupAccount, Title: "账号:"},
		&cobra.Group{ID: groupBrowse, Title: "浏览:"},
		&cobra.Group{ID: groupLibrary, Title: "收藏与时间线:"},
		&cobra.Group{ID: groupWrite, Title: "互动:"},
		&cobra.Group{ID: groupCreator, Title: "创作中心:"},
		&cobra.Group{ID: groupTools, Title: "工具:"},
	)

	flags := root.PersistentFlags()
	flags.BoolVarP(&a.Verbose, "verbose", "v", false, "输出调试日志到 stderr")
	flags.BoolVar(&a.JSONFlag, "json", false, "输出 JSON 信封")
	flags.BoolVar(&a.YAMLFlag, "yaml", false, "输出 YAML 信封（推荐给 AI Agent）")
	flags.StringVar(&a.Cookie, "cookie", "", "直接传入浏览器 Cookie（需包含 SESSDATA）")
	flags.BoolVar(&a.NoBrowser, "no-browser", false, "禁止从本地浏览器自动导入 Cookie")
	flags.StringVar(&a.ConfigDir, "config-dir", "", "覆盖配置目录（默认 ~/.config/bili-cli）")
	flags.DurationVar(&a.Timeout, "timeout", a.Timeout, "HTTP 请求超时（如 30s）")

	for _, cmd := range newAccountCommands(a) {
		cmd.GroupID = groupAccount
		root.AddCommand(cmd)
	}
	for _, cmd := range newBrowseCommands(a) {
		cmd.GroupID = groupBrowse
		root.AddCommand(cmd)
	}
	for _, cmd := range newLibraryCommands(a) {
		cmd.GroupID = groupLibrary
		root.AddCommand(cmd)
	}
	for _, cmd := range newWriteCommands(a) {
		cmd.GroupID = groupWrite
		root.AddCommand(cmd)
	}
	for _, cmd := range newCreatorCommands(a) {
		cmd.GroupID = groupCreator
		root.AddCommand(cmd)
	}
	for _, cmd := range newToolCommands(a) {
		cmd.GroupID = groupTools
		root.AddCommand(cmd)
	}
	return root
}
