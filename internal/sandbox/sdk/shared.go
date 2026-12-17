package sdk

import "encoding/json"

type sharedReply struct {
	Found bool            `json:"found"`
	Value json.RawMessage `json:"value"`
}

func sharedCall(op, key string, value json.RawMessage) (sharedReply, error) {
	args, err := json.Marshal(map[string]any{"op": op, "key": key, "value": value})
	if err != nil {
		return sharedReply{}, err
	}
	raw, err := callToolRaw("__shared", args)
	if err != nil {
		return sharedReply{}, err
	}
	var reply sharedReply
	if len(raw) > 0 && string(raw) != "null" {
		err = json.Unmarshal(raw, &reply)
	}
	return reply, err
}

func SharedSet(key string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = sharedCall("set", key, raw)
	return err
}

func SharedGet[T any](key string) (T, bool, error) {
	var value T
	reply, err := sharedCall("get", key, nil)
	if err != nil || !reply.Found {
		return value, false, err
	}
	err = json.Unmarshal(reply.Value, &value)
	return value, err == nil, err
}

func SharedDelete(key string) error {
	_, err := sharedCall("delete", key, nil)
	return err
}

func SharedLock(key string) error {
	_, err := sharedCall("lock", key, nil)
	return err
}

func SharedUnlock(key string) error {
	_, err := sharedCall("unlock", key, nil)
	return err
}

func SharedUpdate[T any](key string, fn func(current T, found bool) (T, error)) error {
	if err := SharedLock(key); err != nil {
		return err
	}
	defer SharedUnlock(key)
	current, found, err := SharedGet[T](key)
	if err != nil {
		return err
	}
	next, err := fn(current, found)
	if err != nil {
		return err
	}
	return SharedSet(key, next)
}
