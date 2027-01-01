//go:build !darwin

package platform

import "errors"

// New is where the Windows (WebView2) host plugs in.
func New() (Host, error)  { return nil, errors.New("Kuwait Cocktail does not support this OS yet") }
func NewSecrets() Secrets { return none{} }

type none struct{}

func (none) Get(string) (string, error) { return "", nil }
func (none) Set(string, string) error   { return errors.New("no credential store on this OS yet") }
