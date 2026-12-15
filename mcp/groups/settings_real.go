package groups

import (
	"context"
	"os"

	"github.com/stubbedev/lys/desktop/config"
)

type RealSettings struct{}

func NewRealSettings() *RealSettings { return &RealSettings{} }

func (r *RealSettings) open() (*config.Service, error) {
	dir, err := config.Dir(os.Getenv)
	if err != nil {
		return nil, err
	}
	return config.Load(dir, config.DiscardDiagnostics), nil
}

func (r *RealSettings) Sections(context.Context) ([]string, error) {
	sections := config.DocSections()
	out := make([]string, len(sections))
	for i, sec := range sections {
		out[i] = sec.Name
	}
	return out, nil
}

func (r *RealSettings) Get(ctx context.Context, path string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	svc, err := r.open()
	if err != nil {
		return nil, err
	}
	return svc.GetByPath(path)
}

func (r *RealSettings) Default(ctx context.Context, path string) (any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return config.DefaultValue(path)
}

func (r *RealSettings) Set(ctx context.Context, path string, value any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	svc, err := r.open()
	if err != nil {
		return err
	}
	if err := svc.SetByPath(path, value); err != nil {
		return err
	}
	return svc.Save()
}

func (r *RealSettings) Reset(ctx context.Context, path string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	svc, err := r.open()
	if err != nil {
		return false, err
	}
	cleared, err := svc.ResetByPath(path)
	if err != nil {
		return false, err
	}
	if cleared {
		if err := svc.Save(); err != nil {
			return false, err
		}
	}
	return cleared, nil
}

func (r *RealSettings) ResetAll(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	svc, err := r.open()
	if err != nil {
		return err
	}
	return svc.ResetAllRuntime()
}
