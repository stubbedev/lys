package wmclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/stubbedev/lys/lib/wmipc"
)

const flatVersion = 1

type flatUpgrade struct {
	Request wmipc.Kind `json:"request"`
	wmipc.UpgradeParams
}

type flatAnswer struct {
	Error  string               `json:"error"`
	Result *wmipc.UpgradeResult `json:"result"`
}

// Upgrade hands the session to another lys-wm binary and waits up to two
// minutes for it to take over. It is the one request that is also made
// of a lys-wm of protocol version 1, whose requests and errors are flat:
// a session leaves that version by upgrading.
func (c *Client) Upgrade(ctx context.Context, params wmipc.UpgradeParams) (wmipc.UpgradeResult, error) {
	result, err := c.upgrade(ctx, params)
	if err == nil && result == nil {
		err = errNoResult
	}
	if err != nil {
		return wmipc.UpgradeResult{}, about(wmipc.KindUpgrade, err)
	}
	return *result, nil
}

func (c *Client) upgrade(ctx context.Context, params wmipc.UpgradeParams) (*wmipc.UpgradeResult, error) {
	line, err := c.ask(ctx, wmipc.Request[wmipc.UpgradeParams]{Request: wmipc.KindUpgrade, Params: params}, within(upgradeTimeout))
	if err != nil {
		return nil, err
	}
	result, err := decode[wmipc.UpgradeResult](line)
	if version, ok := errors.AsType[*VersionError](err); !ok || version.Server != flatVersion {
		return result, err
	}
	answer, err := decodeFlat(line)
	if err != nil || answer.Error == "" {
		return answer.Result, err
	}
	line, err = c.ask(ctx, flatUpgrade{Request: wmipc.KindUpgrade, UpgradeParams: params}, within(upgradeTimeout))
	if err != nil {
		return nil, err
	}
	answer, err = decodeFlat(line)
	if err == nil && answer.Error != "" {
		err = &wmipc.Error{Code: wmipc.CodeRefused, Message: answer.Error}
	}
	return answer.Result, err
}

func decodeFlat(line []byte) (flatAnswer, error) {
	var answer flatAnswer
	if err := json.Unmarshal(line, &answer); err != nil {
		return flatAnswer{}, fmt.Errorf("decode the version %d answer %.200q: %w", flatVersion, line, err)
	}
	return answer, nil
}
