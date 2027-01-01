package wireshark

import (
	"bufio"
	"context"
	"io"
	"os/exec"
	"strings"
)

// packetStreamMode 说明 tshark 标准输出里「一个匹配报文」如何计数。
type packetStreamMode int

const (
	// streamFields: tshark -T fields 每个匹配报文固定输出一行。
	streamFields packetStreamMode = iota
	// streamJSON: tshark -T json 输出一个 JSON 数组，每个报文对象以单独一行
	// `  {` 开头、`  }` 收尾（缩进由 tshark 固定生成，字段值都在单行内）。
	streamJSON
)

// commandStreamer 是 runProcessLimited 的测试接缝。
type commandStreamer func(ctx context.Context, path string, limit int, mode packetStreamMode, args ...string) (commandResult, error)

// collectLimited 从 tshark 标准输出收集最多 limit 个匹配报文。
//
// 背景（O14）：tshark -c N 是「只读前 N 个报文」，显示过滤器只在读到的 N 个
// 报文里生效；带过滤器时后面的匹配帧会全部漏掉（实测 25 包抓包里第 24 帧的
// SYN 重传，analyze_errors max_packets=10 返回 []，设 5000 才出现）。这里改成
// 让 tshark 用过滤器扫全文件，读端数到第 limit 个匹配报文（或下一个报文对象
// 开头 / 字节超限）时停止，再由调用方终止 tshark。
//
// 返回：输出文本、已收匹配报文数、是否因超出字节上限截断、是否因达到 limit 主动停止。
func collectLimited(r io.Reader, limit int, mode packetStreamMode, maxBytes int) (string, int, bool, bool, error) {
	reader := bufio.NewReaderSize(r, 64*1024)
	var out strings.Builder
	packets := 0
	truncated := false
	stopped := false
	for {
		line, readErr := reader.ReadString('\n')
		if line != "" {
			if mode == streamJSON && strings.TrimRight(line, "\r\n") == "  {" {
				if packets >= limit {
					stopped = true
					break
				}
				packets++
			}
			if out.Len()+len(line) > maxBytes {
				truncated = true
				stopped = true
				break
			}
			out.WriteString(line)
			if mode == streamFields {
				// 匹配到但所选字段全空的报文也会输出一个空行，同样算一个报文。
				packets++
				if packets >= limit {
					stopped = true
					break
				}
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			return out.String(), packets, truncated, stopped, readErr
		}
	}
	text := out.String()
	if mode == streamJSON && stopped && !truncated {
		// 停在下一个报文对象的 `  {` 行之前：去掉上一帧对象后的逗号并补上数组右括号。
		text = strings.TrimRight(text, " \t\r\n")
		text = strings.TrimSuffix(text, ",")
		text += "\n]"
	}
	return text, packets, truncated, stopped, nil
}

// runProcessLimited 启动 tshark，读够 limit 个匹配报文后主动结束进程。
// 进程结束后其余输出不再需要，被我们主动终止不算错误；tshark 自己失败退出
// （过滤器语法错误等）仍按错误返回，stderr 留给上层拼错误文案。
func runProcessLimited(ctx context.Context, path string, limit int, mode packetStreamMode, args ...string) (commandResult, error) {
	cmd := exec.CommandContext(ctx, path, args...)
	hideConsole(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return commandResult{}, err
	}
	stderr := &cappedBuffer{limit: maxErrorBytes}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return commandResult{}, err
	}
	text, _, truncated, stopped, collectErr := collectLimited(stdout, limit, mode, maxResultBytes)
	res := commandResult{stdout: text, stderr: stderr.buf.String(), truncated: truncated}
	if stopped {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		return res, nil
	}
	waitErr := cmd.Wait()
	if collectErr != nil && waitErr == nil {
		waitErr = collectErr
	}
	if waitErr != nil {
		return res, waitErr
	}
	if ctx.Err() != nil {
		return res, ctx.Err()
	}
	return res, nil
}
