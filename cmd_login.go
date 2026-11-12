package main

import (
	"context"
	"fmt"
	"os"
	"strings"

	"foundry-quota-sentinel/internal/config"
	"foundry-quota-sentinel/pkg/sdk/auth"
	"foundry-quota-sentinel/pkg/sdk/providers/commandcode"
	"foundry-quota-sentinel/pkg/sdk/providers/deepseek"
	"foundry-quota-sentinel/pkg/sdk/providers/kimi"
	"foundry-quota-sentinel/pkg/sdk/providers/ollama"
	"foundry-quota-sentinel/pkg/sdk/providers/opencode"
)

func cmdLoginOpenCode() {
	explicit := ""
	if len(os.Args) > 2 {
		explicit = strings.TrimSpace(os.Args[2])
	}
	name := explicit
	fmt.Println("正在打开 OpenCode Go 登录窗口，请登录后进入 Go 订阅用量页（/console/go）…")
	validate := func(cookie, wsid string) bool {
		q := &opencode.OpenCodeQuerier{Cookie: cookie, WorkspaceID: wsid}
		_, err := q.FetchQuota()
		return err == nil
	}
	cookie, wsid, err := auth.RunOpenCodeLogin(validate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "登录失败: %v\n", err)
		os.Exit(1)
	}
	if name == "" {
		name = "OpenCode"
	}
	// 添加账户（未指定名字）时按身份推导账户名；重登录保持原名字。
	identity, legacyKey := deriveOpenCodeIdentity(cookie, wsid)
	name = resolveAccountName("opencode", explicit, identity, legacyKey)
	if err := config.Mutate(func(c *config.Config) error {
		c.AddProfile(name, config.Profile{Cookie: cookie, WorkspaceID: wsid})
		c.ActiveProfile = name
		return nil
	}); err != nil {
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FQS_ACCOUNT_NAME=%s\n", name)
	fmt.Printf("OK OpenCode Go 账户 %q 已保存 (workspace %s)\n", name, wsid)
}

func cmdLoginCommandCode() {
	explicit := ""
	if len(os.Args) > 2 {
		explicit = strings.TrimSpace(os.Args[2])
	}
	name := explicit
	fmt.Println("正在打开 CommandCode 登录窗口，请登录后进入你的用量页…")
	// 验证只看"凭据能不能用"，不看额度能不能解析：计划过期/字段漂移不应把
	// 一次成功登录判成失败。真实错误另存下来，否则卡片只能看到笼统的验证失败。
	var validateErr error
	validate := func(cookie, userName string) bool {
		q := &commandcode.CommandCodeQuerier{Cookie: cookie, UserName: userName}
		if err := q.VerifyCredential(); err != nil {
			validateErr = err
			return false
		}
		return true
	}
	cookie, userName, err := auth.RunCommandCodeLogin(validate)
	if err != nil {
		if validateErr != nil {
			fmt.Fprintf(os.Stderr, "登录失败: %v\n", validateErr)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stderr, "登录失败: %v\n", err)
		os.Exit(1)
	}
	identity, legacyKey := deriveCommandCodeIdentity(cookie)
	name = resolveAccountName("commandcode", explicit, identity, legacyKey)
	if err := config.Mutate(func(c *config.Config) error {
		c.UpsertCommandCodeAccount(config.CommandCodeAccount{Name: name, Cookie: cookie, UserName: userName})
		return nil
	}); err != nil {
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FQS_ACCOUNT_NAME=%s\n", name)
	fmt.Printf("OK CommandCode 账户 %q 已保存 (user %s)\n", name, userName)
}

func cmdLoginDeepSeek() {
	explicit := ""
	if len(os.Args) > 2 {
		explicit = strings.TrimSpace(os.Args[2])
	}
	name := explicit
	fmt.Println("正在打开登录窗口，请在窗口内完成 DeepSeek 登录…")
	validate := func(t string) bool {
		q := &deepseek.DeepSeekWebQuerier{Token: t}
		_, err := q.FetchSummary()
		return err == nil
	}
	token, webStore, err := auth.RunDeepSeekLogin(validate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "登录失败: %v\n", err)
		os.Exit(1)
	}
	identity := deriveDeepSeekIdentity(token)
	name = resolveAccountName("deepseek", explicit, identity, token)
	if err := config.Mutate(func(c *config.Config) error {
		c.UpsertDeepSeekAccount(config.DeepSeekAccount{Name: name, Token: token, WebStore: webStore})
		return nil
	}); err != nil {
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FQS_ACCOUNT_NAME=%s\n", name)
	fmt.Printf("OK DeepSeek 账户 %q 已保存\n", name)
}

func cmdLoginOllama() {
	explicit := ""
	if len(os.Args) > 2 {
		explicit = strings.TrimSpace(os.Args[2])
	}
	name := explicit
	fmt.Println("正在打开 Ollama 系统浏览器临时窗口，请在窗口内完成登录…")
	credentials, err := auth.RunOllamaLogin()
	if err != nil {
		fmt.Fprintf(os.Stderr, "登录失败: %v\n", err)
		os.Exit(1)
	}
	identity := deriveOllamaIdentity(credentials.Cookie, credentials.UserAgent)
	name = resolveAccountName("ollama", explicit, identity, "")
	if err := config.Mutate(func(c *config.Config) error {
		c.UpsertOllamaAccount(config.OllamaAccount{Name: name, Cookie: credentials.Cookie, UserAgent: credentials.UserAgent})
		return nil
	}); err != nil {
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("FQS_ACCOUNT_NAME=%s\n", name)
	if _, err := (&ollama.OllamaQuerier{Cookie: credentials.Cookie, UserAgent: credentials.UserAgent}).FetchQuota(); err != nil {
		fmt.Fprintf(os.Stderr, "Ollama 账户已保存，但读取额度失败: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("OK Ollama 账户 %q 已保存\n", name)
}

func cmdLoginKimi() {
	explicit := ""
	if len(os.Args) > 2 {
		explicit = strings.TrimSpace(os.Args[2])
	}
	name := explicit
	fmt.Println("正在打开 Kimi 登录窗口，请在窗口内完成 Kimi 登录…")
	validate := func(accessToken string) bool {
		q := &kimi.KimiQuerier{AccessToken: accessToken}
		_, err := q.FetchQuota(context.Background())
		return err == nil
	}
	env, err := auth.RunKimiLogin(validate)
	if err != nil {
		fmt.Fprintf(os.Stderr, "登录失败: %v\n", err)
		os.Exit(1)
	}

	identity := deriveKimiIdentity(env)
	name = resolveAccountName("kimi", explicit, identity, identity.ID)

	release, lerr := config.AcquireKimiAccountLock(name)
	if lerr != nil {
		fmt.Fprintf(os.Stderr, "登录保存锁失败: %v\n", lerr)
		os.Exit(1)
	}
	if err := config.Mutate(func(c *config.Config) error {
		c.UpsertKimiAccount(config.KimiAccount{Name: name, Auth: env})
		return nil
	}); err != nil {
		release()
		fmt.Fprintf(os.Stderr, "保存失败: %v\n", err)
		os.Exit(1)
	}
	release()
	fmt.Printf("FQS_ACCOUNT_NAME=%s\n", name)
	fmt.Printf("OK Kimi 账户 %q 已保存\n", name)
}
