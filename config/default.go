package config

import "github.com/Sn0wo2/CatSync/config/reader"

const (
	contentTypeHeader    = "Content-Type"
	htmlContentType      = "text/html; charset=utf-8"
	plainTextContentType = "text/plain; charset=utf-8"
)

const DefaultNotFoundHTML = `<!DOCTYPE html>
<html lang="en">
<head>
    <meta charset="UTF-8">
    <meta name="viewport" content="width=device-width, initial-scale=1.0">
    <title>404 | CatSync</title>
    <style>
        *{margin:0;padding:0;box-sizing:border-box}
        body{font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',system-ui,sans-serif;display:flex;justify-content:center;align-items:center;min-height:100vh;background:#0a0a0a;color:#e0e0e0}
        .c{text-align:center;padding:2rem}
        .code{font-size:8rem;font-weight:200;letter-spacing:-.04em;line-height:1;color:#fff}
        .line{width:48px;height:1px;background:#333;margin:1.5rem auto}
        .msg{font-size:.875rem;color:#666;letter-spacing:.08em;text-transform:uppercase}
        .link{display:inline-block;margin-top:2.5rem;font-size:.75rem;color:#555;text-decoration:none;letter-spacing:.06em;border-bottom:1px solid #333;padding-bottom:2px;transition:color .2s,border-color .2s}
        .link:hover{color:#fff;border-color:#fff}
    </style>
</head>
<body>
    <div class="c">
        <div class="code">404</div>
        <div class="line"></div>
        <p class="msg">Not Found</p>
        <a href="https://github.com/Sn0wo2/CatSync" class="link" target="_blank" rel="noopener">CatSync</a>
    </div>
</body>
</html>`

var defaultConfig = Config{
	Log: Log{
		Level:      "debug",
		Dir:        "./logs",
		FileFormat: "2006-01-02.log",
	},
	Server: Server{
		Address: ":3000",
	},
	Modifiers: []Modifiers{
		{
			ResponseHeader: &ActionModifierResponseHeader{
				Header: map[string][]string{
					"Server":            {"CatSync"},
					"X-CatSync-Version": {"${VERSION}"},
				},
			},
			Version: &ActionModifierVersion{Placeholder: "${VERSION}"},
		},
	},
	Actions: []Action{
		{
			Route: "^/$",
			Type:  ActionServer,
			Modifiers: Modifiers{
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {htmlContentType}},
				},
			},
			Server: &ActionServerData{Directory: "server/welcome"},
		},
		{
			Route: "^/string$",
			Type:  ActionString,
			Modifiers: Modifiers{
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "ActionString: plain text response\n"}},
		},
		{
			Route: "^/file$",
			Type:  ActionFile,
			Modifiers: Modifiers{
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{"Cache-Control": {"public, max-age=60"}},
				},
			},
			File: &ActionFileData{Path: "./data/hello.txt"},
		},
		{
			Route: "^/status/200$",
			Type:  ActionString,
			Modifiers: Modifiers{
				Status: &ActionModifierStatus{Status: 200},
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "Status: 200 OK\n"}},
		},
		{
			Route: "^/status/201$",
			Type:  ActionString,
			Modifiers: Modifiers{
				Status: &ActionModifierStatus{Status: 201},
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "Status: 201 Created\n"}},
		},
		{
			Route: "^/status/204$",
			Type:  ActionString,
			Modifiers: Modifiers{
				Status: &ActionModifierStatus{Status: 204},
			},
			String: &ActionStringData{},
		},
		{
			Route: "^/headers$",
			Type:  ActionString,
			Modifiers: Modifiers{
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{
						contentTypeHeader: {plainTextContentType},
						"X-Global":        {"from-global-modifier"},
					},
				},
			},
			String: &ActionStringData{
				Modifiers: Modifiers{
					ResponseHeader: &ActionModifierResponseHeader{
						Header: map[string][]string{"X-Payload": {"from-payload"}},
					},
				},
				Content: &reader.String{Content: "Headers demo - check response headers:\n- X-Global: from-global-modifier\n- X-Payload: from-payload\n"},
			},
		},
		{
			Route: "^/auth$",
			Type:  ActionString,
			Modifiers: Modifiers{
				Auth: &ActionModifierAuth{
					Header:   map[string][]string{"X-Token": {"^secret$"}},
					Fallback: ActionModifierAuthFallback{Type: AuthFallbackNext},
				},
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "Auth success! (X-Token: secret)\n"}},
		},
		{
			Route: "^/auth/jump$",
			Type:  ActionString,
			Modifiers: Modifiers{
				Auth: &ActionModifierAuth{
					Header:   map[string][]string{"X-Token": {"^secret$"}},
					Fallback: ActionModifierAuthFallback{Type: AuthFallbackJump, JumpLabel: "auth-fallback"},
				},
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "Auth success with jump!\n"}},
		},
		{
			Route: "^/auth/fallback$",
			Label: "auth-fallback",
			Type:  ActionString,
			Modifiers: Modifiers{
				Status: &ActionModifierStatus{Status: 401},
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			String: &ActionStringData{Content: &reader.String{Content: "Auth failed - jumped to fallback\n"}},
		},
		{
			Route: "^/reload$",
			Type:  ActionReload,
			Modifiers: Modifiers{
				ResponseHeader: &ActionModifierResponseHeader{
					Header: map[string][]string{contentTypeHeader: {plainTextContentType}},
				},
			},
			Reload: &ActionReloadData{},
		},
		{
			Type: ActionServer,
			Modifiers: Modifiers{
				Status: &ActionModifierStatus{Status: 404},
			},
			Server: &ActionServerData{
				Directory:    "server/welcome",
				NotFoundHTML: &reader.String{Content: DefaultNotFoundHTML},
			},
		},
	},
}
