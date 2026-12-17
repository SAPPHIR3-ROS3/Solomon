package host

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
)

type ToolCaller interface {
	Call(ctx context.Context, name string, args json.RawMessage) (json.RawMessage, error)
}

type Handler func(ctx context.Context, req []byte) []byte

type rpcReq struct {
	Tool string          `json:"tool"`
	Args json.RawMessage `json:"args"`
}

type rpcResp struct {
	OK     bool            `json:"ok"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}

func Register(ctx context.Context, r wazero.Runtime, caller ToolCaller) error {
	return RegisterHandler(ctx, r, CallerHandler(caller))
}

func RegisterHandler(ctx context.Context, r wazero.Runtime, handler Handler) error {
	builder := r.NewHostModuleBuilder("solomon")
	builder.NewFunctionBuilder().
		WithFunc(func(ctx context.Context, m api.Module, inPtr, inLen, outPtr, outCap uint32) uint32 {
			return hostRPC(ctx, m, handler, inPtr, inLen, outPtr, outCap)
		}).
		Export("rpc")
	_, err := builder.Instantiate(ctx)
	return err
}

func CallerHandler(caller ToolCaller) Handler {
	return func(ctx context.Context, req []byte) []byte {
		tool, args, err := DecodeRequest(req)
		if err != nil {
			return Respond(nil, err)
		}
		return Respond(caller.Call(ctx, tool, args))
	}
}

func DecodeRequest(b []byte) (string, json.RawMessage, error) {
	var req rpcReq
	if err := json.Unmarshal(b, &req); err != nil {
		return "", nil, err
	}
	return req.Tool, req.Args, nil
}

func Respond(result json.RawMessage, err error) []byte {
	if err != nil {
		resp, _ := json.Marshal(rpcResp{OK: false, Error: err.Error()})
		return resp
	}
	resp, err := json.Marshal(rpcResp{OK: true, Result: result})
	if err != nil {
		resp, _ = json.Marshal(rpcResp{OK: false, Error: err.Error()})
	}
	return resp
}

func hostRPC(ctx context.Context, m api.Module, handler Handler, inPtr, inLen, outPtr, outCap uint32) uint32 {
	mem := m.Memory()
	if mem == nil {
		return ^uint32(0)
	}
	reqBytes, ok := mem.Read(inPtr, inLen)
	if !ok {
		return ^uint32(0)
	}
	return writeOut(mem, outPtr, outCap, handler(ctx, append([]byte(nil), reqBytes...)))
}

func writeOut(mem api.Memory, outPtr, outCap uint32, b []byte) uint32 {
	if uint32(len(b)) > outCap {
		return ^uint32(0)
	}
	if !mem.Write(outPtr, b) {
		return ^uint32(0)
	}
	return uint32(len(b))
}

func FormatRunError(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprintf("%v", err)
}
