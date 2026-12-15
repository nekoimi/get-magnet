package translation

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/sha256"
	"database/sql"
	"errors"
	"log"
	"strings"
	"sync"
	"sync/atomic"
)

type Repository interface {
	LoadTranslation(context.Context) (Config, []byte, error)
	SaveTranslation(context.Context, Config, []byte) error
}

type Update struct {
	Config
	Key      string `json:"api_key"`
	ClearKey bool   `json:"clear_key"`
}

type Status struct {
	Config
	HasKey         bool `json:"has_key"`
	KeyUnavailable bool `json:"key_unavailable"`
}

// Publish an immutable client after committing a change. In-flight translations
// retain the provider and model they started with.
type Settings struct {
	repo    Repository
	cipher  cipher.AEAD
	mu      sync.Mutex
	current atomic.Pointer[Service]
}

func Open(ctx context.Context, repo Repository, secret string, legacy Config) (*Settings, error) {
	// The v1 derivation label is part of the stored key format, independent of the project name.
	key, err := hkdf.Key(sha256.New, []byte(secret), nil, "scrapio/translation/api-key/v1", 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCMWithRandomNonce(block)
	if err != nil {
		return nil, err
	}
	s := &Settings{repo: repo, cipher: aead}
	c, sealed, err := repo.LoadTranslation(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		// Import old deployments exactly once, including the disabled state.
		legacy.Revision = 1
		svc, e := New(legacy)
		if e != nil {
			// An incomplete legacy configuration must not block access to the settings UI.
			log.Printf("旧翻译配置无效，请在系统设置中重新配置翻译服务：%v", e)
			svc, e = New(Config{Revision: 1})
			if e != nil {
				return nil, e
			}
		}
		if e = s.persist(ctx, svc); e != nil {
			return nil, e
		}
		return s, nil
	}
	if err != nil {
		return nil, err
	}
	unavailable := false
	if len(sealed) > 0 {
		raw, e := aead.Open(nil, nil, sealed, []byte(c.BaseURL))
		if e != nil {
			// A rotated application secret should not prevent the application from starting.
			c.Enabled = false
			unavailable = true
		} else {
			c.APIKey = string(raw)
		}
	}
	svc, err := New(c)
	if err != nil {
		return nil, err
	}
	svc.keyUnavailable = unavailable
	s.current.Store(svc)
	return s, nil
}

func (s *Settings) Current() Translator { return s.current.Load() }

func (s *Settings) Status() Status {
	svc := s.current.Load()
	return Status{Config: svc.Status(), HasKey: svc.cfg.APIKey != "", KeyUnavailable: svc.keyUnavailable}
}

func (s *Settings) persist(ctx context.Context, svc *Service) error {
	var sealed []byte
	if svc.cfg.APIKey != "" {
		sealed = s.cipher.Seal(nil, nil, []byte(svc.cfg.APIKey), []byte(svc.cfg.BaseURL))
	}
	if e := s.repo.SaveTranslation(ctx, svc.Status(), sealed); e != nil {
		return e
	}
	s.current.Store(svc)
	return nil
}

func (s *Settings) prepare(u Update) (*Service, error) {
	old := s.current.Load()
	c := u.Config
	if c.Revision != old.cfg.Revision {
		return nil, errors.New("翻译设置已更新，请刷新页面后重试")
	}
	if c.Timeout < 1 || c.Timeout > 300 {
		return nil, errors.New("翻译超时须为 1 到 300 秒")
	}
	c.APIKey = strings.TrimSpace(u.Key)
	switch {
	case u.ClearKey:
		if c.Enabled || c.APIKey != "" {
			return nil, errors.New("请先关闭翻译并清空输入框后再移除密钥")
		}
	case c.APIKey == "":
		if old.keyUnavailable {
			return nil, errors.New("无法读取已保存的密钥，请重新填写或移除")
		}
		if old.cfg.APIKey != "" && strings.TrimRight(strings.TrimSpace(c.BaseURL), "/") != old.cfg.BaseURL {
			return nil, errors.New("更换接口地址时，请重新填写 API 密钥或移除原密钥")
		}
		c.APIKey = old.cfg.APIKey
	}
	svc, err := New(c)
	if err != nil {
		return nil, err
	}
	svc.slot = old.slot
	return svc, nil
}

func (s *Settings) Save(ctx context.Context, u Update) (Status, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	svc, e := s.prepare(u)
	if e != nil {
		return Status{}, e
	}
	svc.cfg.Revision++
	if e = s.persist(ctx, svc); e != nil {
		return Status{}, e
	}
	return s.Status(), nil
}

// A test can use an unsaved draft without enabling the platform or altering jobs.
func (s *Settings) Test(ctx context.Context, draft *Update) (string, error) {
	svc := s.current.Load()
	if draft != nil {
		u := *draft
		u.Enabled = true
		var err error
		svc, err = s.prepare(u)
		if err != nil {
			return "", err
		}
	}
	return svc.Translate(ctx, "Hello, world!")
}
