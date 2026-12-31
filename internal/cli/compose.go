package cli

import (
	"io"
	"strings"

	"github.com/spf13/cobra"
)

// combinableCommands 表示支持在同一条命令行中按顺序组合执行的命令。
var combinableCommands = map[string]bool{
	"clean":   true,
	"build":   true,
	"test":    true,
	"package": true,
	"release": true,
	"verify":  true,
}

type plannedCommand struct {
	name string
	args []string
}

// executeArgs 解析并执行命令行参数。多个生命周期命令会按顺序拆分为独立的
// cobra 调用；无法识别为组合命令时保持原有的单命令执行行为。
func executeArgs(args []string, out, errOut io.Writer) error {
	root := NewRoot()
	root.SetOut(out)
	root.SetErr(errOut)
	plans := planCommandArgs(root, args)
	if len(plans) == 0 {
		root.SetArgs(args)
		return root.Execute()
	}
	for _, plan := range plans {
		cmd := NewRoot()
		cmd.SetOut(out)
		cmd.SetErr(errOut)
		cmd.SetArgs(plan)
		if err := cmd.Execute(); err != nil {
			return err
		}
	}
	return nil
}

// planCommandArgs 将命令行拆分为按序执行的命令参数列表。返回 nil 表示按原始
// 参数执行单条 cobra 命令（例如非组合命令、帮助或参数错误）。
func planCommandArgs(root *cobra.Command, args []string) [][]string {
	commands := make(map[string]*cobra.Command)
	for _, c := range root.Commands() {
		commands[c.Name()] = c
	}
	var globalFlags []string
	var steps []plannedCommand
	var currentCmd *cobra.Command
	appendToken := func(tokens ...string) {
		steps[len(steps)-1].args = append(steps[len(steps)-1].args, tokens...)
	}
	for i := 0; i < len(args); {
		arg := args[i]
		if arg == "--" {
			if currentCmd == nil {
				return nil
			}
			appendToken("--")
			appendToken(args[i+1:]...)
			break
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			if arg == "-h" || arg == "--help" || arg == "-?" {
				return nil
			}
			resolved := resolveFlag(root, currentCmd, arg)
			if resolved.unknown || (currentCmd == nil && !resolved.global) {
				return nil
			}
			consume := 1
			if resolved.needsNext {
				if i+1 >= len(args) {
					return nil
				}
				consume = 2
			}
			tokens := args[i : i+consume]
			if resolved.global {
				globalFlags = append(globalFlags, tokens...)
			} else {
				appendToken(tokens...)
			}
			i += consume
			continue
		}
		if cmd, ok := commands[arg]; ok && combinableCommands[arg] {
			steps = append(steps, plannedCommand{name: arg})
			currentCmd = cmd
			i++
			continue
		}
		if currentCmd == nil {
			// 首个非 flag 参数不是可组合命令，保持单命令行为。
			return nil
		}
		appendToken(arg)
		i++
	}
	if len(steps) == 0 {
		return nil
	}
	hasPackage := false
	for _, step := range steps {
		if step.name == "package" {
			hasPackage = true
			break
		}
	}
	plans := make([][]string, 0, len(steps))
	for _, step := range steps {
		// package 已包含完整 build 生命周期，不再重复执行单独声明的 build。
		if hasPackage && step.name == "build" {
			continue
		}
		plan := make([]string, 0, len(globalFlags)+1+len(step.args))
		plan = append(plan, globalFlags...)
		plan = append(plan, step.name)
		plan = append(plan, step.args...)
		plans = append(plans, plan)
	}
	return plans
}

type flagResolution struct {
	unknown   bool
	global    bool
	needsNext bool
}

func resolveFlag(root, current *cobra.Command, token string) flagResolution {
	if strings.HasPrefix(token, "--") {
		body := token[2:]
		name := body
		inline := false
		if idx := strings.IndexByte(body, '='); idx >= 0 {
			name, inline = body[:idx], true
		}
		if f := root.PersistentFlags().Lookup(name); f != nil {
			return flagResolution{global: true, needsNext: !inline && f.NoOptDefVal == ""}
		}
		if current != nil {
			if f := current.Flags().Lookup(name); f != nil {
				return flagResolution{needsNext: !inline && f.NoOptDefVal == ""}
			}
		}
		return flagResolution{unknown: true}
	}
	body := token[1:]
	if body == "" {
		return flagResolution{unknown: true}
	}
	sawGlobal, sawLocal := false, false
	for i := 0; i < len(body); i++ {
		ch := body[i : i+1]
		f := root.PersistentFlags().ShorthandLookup(ch)
		global := f != nil
		if f == nil && current != nil {
			f = current.Flags().ShorthandLookup(ch)
		}
		if f == nil {
			return flagResolution{unknown: true}
		}
		if global {
			sawGlobal = true
		} else {
			sawLocal = true
		}
		if f.NoOptDefVal == "" {
			if sawGlobal && sawLocal {
				return flagResolution{unknown: true}
			}
			return flagResolution{global: sawGlobal, needsNext: i == len(body)-1}
		}
	}
	if sawGlobal && sawLocal {
		return flagResolution{unknown: true}
	}
	return flagResolution{global: sawGlobal}
}
