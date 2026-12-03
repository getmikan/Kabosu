package main

import "context"

// UnbindMikanDevice unbinds a bound device of the active subscription by the
// subscriber's rules on its mikan panel (POST app/devices/<id>/unbind), then
// reads the account again.
func (a *App) UnbindMikanDevice(deviceID int64) MikanActionResult {
	p, ok := a.activeMikanProfile()
	if !ok {
		return MikanActionResult{Code: mikanCodeNotMikan}
	}
	if deviceID <= 0 {
		return MikanActionResult{Code: mikanCodeFailed}
	}
	err := mikanUnbind(p.URL, deviceID)
	if err == nil {
		a.appendRuntimeDiag("mikan.unbind", "unbound")
		acc := a.GetMikanAccount(true)
		return MikanActionResult{OK: true, Account: &acc}
	}
	code, retryAfter, after := mikanFailure(err)
	a.appendRuntimeDiag("mikan.unbind", code)
	res := MikanActionResult{Code: code, RetryAfter: retryAfter, After: after}
	if code == mikanCodeNotSupported {
		// 404: the device is no longer bound (the admin or another device
		// unbound it); the screen gets the list as it is now.
		acc := a.GetMikanAccount(true)
		res.Account = &acc
	}
	return res
}

// mikanUnbind asks the panel of a subscription link to unbind a device.
func mikanUnbind(link string, deviceID int64) error {
	api, err := newMikanAPI(link)
	if err != nil {
		return err
	}
	return api.Unbind(context.Background(), deviceID)
}
