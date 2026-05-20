package cdp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"discord_manager/internal/logging"
	"discord_manager/internal/model"
	"github.com/gorilla/websocket"
)

type Tab struct {
	ID                   string `json:"id"`
	Type                 string `json:"type"`
	Title                string `json:"title"`
	URL                  string `json:"url"`
	WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
}

type Client struct {
	logger     *logging.Logger
	httpClient *http.Client
	conn       *websocket.Conn
	currentTab Tab

	writeMu sync.Mutex
	nextID  int64

	pendingMu sync.Mutex
	pending   map[int64]chan response
	readErr   chan error
}

type response struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  *respError      `json:"error"`
	Method string          `json:"method"`
	Params json.RawMessage `json:"params"`
}

type respError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type evaluateResult struct {
	Result struct {
		Value any    `json:"value"`
		Type  string `json:"type"`
	} `json:"result"`
}

type cookiesResult struct {
	Cookies []model.Cookie `json:"cookies"`
}

type PageContext struct {
	Href            string `json:"href"`
	Pathname        string `json:"pathname"`
	Referrer        string `json:"referrer"`
	Title           string `json:"title,omitempty"`
	VisibilityState string `json:"visibility_state,omitempty"`
	HasFocus        bool   `json:"has_focus"`
}

type DiscordRuntimeSnapshot struct {
	Href                      string                    `json:"href"`
	Pathname                  string                    `json:"pathname"`
	Referrer                  string                    `json:"referrer"`
	Title                     string                    `json:"title,omitempty"`
	VisibilityState           string                    `json:"visibility_state,omitempty"`
	HasFocus                  bool                      `json:"has_focus"`
	RouteGuildID              string                    `json:"route_guild_id,omitempty"`
	RouteChannelID            string                    `json:"route_channel_id,omitempty"`
	IsGuildRoute              bool                      `json:"is_guild_route"`
	WebpackAvailable          bool                      `json:"webpack_available"`
	StoreCount                int                       `json:"store_count"`
	StoreNames                []string                  `json:"store_names,omitempty"`
	SelectedGuildID           string                    `json:"selected_guild_id,omitempty"`
	SelectedChannelID         string                    `json:"selected_channel_id,omitempty"`
	SelectedGuildCandidates   []DiscordRuntimeCandidate `json:"selected_guild_candidates,omitempty"`
	SelectedChannelCandidates []DiscordRuntimeCandidate `json:"selected_channel_candidates,omitempty"`
	InterestingStores         []DiscordRuntimeStore     `json:"interesting_stores,omitempty"`
	Notes                     []string                  `json:"notes,omitempty"`
}

type DiscordRuntimeCandidate struct {
	Store  string `json:"store,omitempty"`
	Method string `json:"method,omitempty"`
	Value  string `json:"value,omitempty"`
}

type DiscordRuntimeStore struct {
	Name    string         `json:"name,omitempty"`
	Methods []string       `json:"methods,omitempty"`
	Values  map[string]any `json:"values,omitempty"`
}

const discordAuthTokenExpression = `(() => {
	try {
		if (!Array.isArray(window.webpackChunkdiscord_app)) {
			return "";
		}
		const requireFn = window.webpackChunkdiscord_app.push([[Math.random()], {}, r => r]);
		window.webpackChunkdiscord_app.pop();
		for (const mod of Object.values((requireFn && requireFn.c) || {})) {
			const exp = mod && mod.exports;
			const candidates = [exp, exp && exp.default, exp && exp.Z, exp && exp.ZP];
			for (const candidate of candidates) {
				if (!candidate || typeof candidate.getToken !== "function") {
					continue;
				}
				const token = candidate.getToken();
				if (typeof token === "string" && token.trim() !== "") {
					return token;
				}
			}
		}
		return "";
	} catch (error) {
		return "";
	}
})()`

const discordSuperPropertiesExpression = `(() => {
	try {
		if (!Array.isArray(window.webpackChunkdiscord_app)) {
			return "";
		}
		const hasRequiredKeys = props => {
			return !!props &&
				typeof props === "object" &&
				Object.prototype.hasOwnProperty.call(props, "client_build_number") &&
				typeof props.browser === "string" &&
				props.browser.trim() !== "" &&
				typeof props.os === "string" &&
				props.os.trim() !== "";
		};
		const encodeProps = props => {
			try {
				return btoa(unescape(encodeURIComponent(JSON.stringify(props))));
			} catch (error) {
				return "";
			}
		};
		const decodeProps = encoded => {
			try {
				return JSON.parse(decodeURIComponent(escape(atob(encoded))));
			} catch (error) {
				return null;
			}
		};
		const normalizeEncoded = encoded => {
			if (typeof encoded !== "string") {
				return "";
			}
			const trimmed = encoded.trim();
			if (trimmed === "") {
				return "";
			}
			const decoded = decodeProps(trimmed);
			if (!hasRequiredKeys(decoded)) {
				return "";
			}
			return trimmed;
		};
		const requireFn = window.webpackChunkdiscord_app.push([[Math.random()], {}, r => r]);
		window.webpackChunkdiscord_app.pop();
		for (const mod of Object.values((requireFn && requireFn.c) || {})) {
			const exp = mod && mod.exports;
			const candidates = [exp, exp && exp.default, exp && exp.Z, exp && exp.ZP];
			for (const candidate of candidates) {
				if (!candidate) {
					continue;
				}
				if (typeof candidate.getSuperPropertiesBase64 === "function") {
					const encoded = normalizeEncoded(candidate.getSuperPropertiesBase64());
					if (encoded !== "") {
						return encoded;
					}
				}
				if (typeof candidate.getSuperProperties === "function") {
					const props = candidate.getSuperProperties();
					if (hasRequiredKeys(props)) {
						const encoded = normalizeEncoded(encodeProps(props));
						if (encoded !== "") {
							return encoded;
						}
					}
				}
			}
		}
		return "";
	} catch (error) {
		return "";
	}
})()`

const pageContextExpression = `(() => ({
	href: window.location.href,
	pathname: window.location.pathname,
	referrer: document.referrer,
	title: document.title,
	visibility_state: document.visibilityState || "",
	has_focus: typeof document.hasFocus === "function" ? document.hasFocus() : false
}))()`

const discordRuntimeSnapshotExpression = `(() => {
	const result = {
		href: window.location.href,
		pathname: window.location.pathname,
		referrer: document.referrer,
		title: document.title,
		visibility_state: document.visibilityState || "",
		has_focus: typeof document.hasFocus === "function" ? document.hasFocus() : false,
		route_guild_id: "",
		route_channel_id: "",
		is_guild_route: false,
		webpack_available: Array.isArray(window.webpackChunkdiscord_app),
		store_count: 0,
		store_names: [],
		selected_guild_id: "",
		selected_channel_id: "",
		selected_guild_candidates: [],
		selected_channel_candidates: [],
		interesting_stores: [],
		notes: []
	};
	try {
		const routeMatch = /^\/channels\/([^/]+)\/([^/]+)$/.exec(result.pathname || "");
		if (routeMatch) {
			result.route_guild_id = routeMatch[1] || "";
			result.route_channel_id = routeMatch[2] || "";
			result.is_guild_route = result.route_guild_id !== "" && result.route_channel_id !== "";
		}
		if (!result.webpack_available) {
			result.notes.push("webpack_chunk_unavailable");
			return result;
		}
		const requireFn = window.webpackChunkdiscord_app.push([[Math.random()], {}, r => r]);
		window.webpackChunkdiscord_app.pop();
		const modules = Object.values((requireFn && requireFn.c) || {});
		const seenObjects = new Set();
		const seenStoreNames = new Set();
		const seenGuildCandidates = new Set();
		const seenChannelCandidates = new Set();
		const interestingNamePattern = /selected|channel|guild|member|list|navigation|route/i;
		const guildMethods = ["getGuildId", "getLastSelectedGuildId", "getSelectedGuildId", "getCurrentlySelectedGuildId"];
		const channelMethods = ["getChannelId", "getLastSelectedChannelId", "getSelectedChannelId", "getCurrentlySelectedChannelId"];
		const inspectMethods = ["getGuildId", "getLastSelectedGuildId", "getSelectedGuildId", "getCurrentlySelectedGuildId", "getChannelId", "getLastSelectedChannelId", "getSelectedChannelId", "getCurrentlySelectedChannelId", "getId", "getName", "getState", "getGuildIds"];
		const serialize = value => {
			if (value === null || typeof value === "undefined") {
				return null;
			}
			if (typeof value === "string" || typeof value === "number" || typeof value === "boolean") {
				return value;
			}
			if (Array.isArray(value)) {
				return {
					type: "array",
					length: value.length,
					sample: value.slice(0, 5).map(item => serialize(item))
				};
			}
			if (typeof value === "object") {
				const keys = Object.keys(value).slice(0, 15);
				const summary = { __keys: keys };
				for (const key of keys) {
					const child = value[key];
					if (child === null || typeof child === "undefined") {
						summary[key] = null;
						continue;
					}
					if (typeof child === "string" || typeof child === "number" || typeof child === "boolean") {
						summary[key] = child;
						continue;
					}
					if (Array.isArray(child)) {
						summary[key] = { type: "array", length: child.length };
						continue;
					}
					summary[key] = { type: typeof child };
				}
				return summary;
			}
			return { type: typeof value };
		};
		const safeCall = (obj, method) => {
			try {
				if (obj && typeof obj[method] === "function") {
					return obj[method]();
				}
			} catch (error) {}
			return undefined;
		};
		const recordCandidate = (list, seenSet, storeName, method, value) => {
			if (typeof value !== "string") {
				return;
			}
			const trimmed = value.trim();
			if (trimmed === "") {
				return;
			}
			const key = [storeName || "", method || "", trimmed].join("|");
			if (seenSet.has(key)) {
				return;
			}
			seenSet.add(key);
			list.push({
				store: storeName || "",
				method: method || "",
				value: trimmed
			});
		};
		const isInterestingStore = (storeName, methodNames) => {
			if (typeof storeName === "string" && interestingNamePattern.test(storeName)) {
				return true;
			}
			return methodNames.some(method => interestingNamePattern.test(method));
		};
		const preferredPick = (items, preferredStores) => {
			for (const preferredStore of preferredStores) {
				for (const item of items) {
					if (item.store === preferredStore) {
						return item;
					}
				}
			}
			if (items.length > 0) {
				return items[0];
			}
			return null;
		};

		for (const mod of modules) {
			const exp = mod && mod.exports;
			const candidates = [exp, exp && exp.default, exp && exp.Z, exp && exp.ZP];
			for (const candidate of candidates) {
				if (!candidate || seenObjects.has(candidate)) {
					continue;
				}
				seenObjects.add(candidate);

				const rawName = safeCall(candidate, "getName");
				const storeName = typeof rawName === "string" ? rawName.trim() : "";
				const methodNames = Object.keys(candidate)
					.filter(key => typeof candidate[key] === "function")
					.sort();
				const storeLike = storeName !== "" || methodNames.includes("addChangeListener") || methodNames.includes("getState");
				if (!storeLike) {
					continue;
				}

				result.store_count += 1;
				if (storeName !== "" && !seenStoreNames.has(storeName)) {
					seenStoreNames.add(storeName);
					result.store_names.push(storeName);
				}

				for (const method of guildMethods) {
					recordCandidate(result.selected_guild_candidates, seenGuildCandidates, storeName, method, safeCall(candidate, method));
				}
				for (const method of channelMethods) {
					recordCandidate(result.selected_channel_candidates, seenChannelCandidates, storeName, method, safeCall(candidate, method));
				}

				if (!isInterestingStore(storeName, methodNames)) {
					continue;
				}

				const values = {};
				for (const method of inspectMethods) {
					if (!methodNames.includes(method)) {
						continue;
					}
					const value = safeCall(candidate, method);
					if (typeof value !== "undefined") {
						values[method] = serialize(value);
					}
				}
				result.interesting_stores.push({
					name: storeName,
					methods: methodNames.slice(0, 40),
					values: values
				});
			}
		}

		result.store_names.sort();
		const guildPick = preferredPick(result.selected_guild_candidates, ["SelectedGuildStore", "SelectedChannelStore"]);
		const channelPick = preferredPick(result.selected_channel_candidates, ["SelectedChannelStore", "ChannelStore"]);
		if (guildPick) {
			result.selected_guild_id = guildPick.value;
		}
		if (channelPick) {
			result.selected_channel_id = channelPick.value;
		}
		if (result.interesting_stores.length > 25) {
			result.interesting_stores = result.interesting_stores.slice(0, 25);
		}
		return result;
	} catch (error) {
		if (error && error.message) {
			result.notes.push(String(error.message));
		} else {
			result.notes.push(String(error));
		}
		return result;
	}
})()`

func NewClient(logger *logging.Logger) *Client {
	return &Client{
		logger: logger,
		httpClient: &http.Client{
			Timeout: 10 * time.Second,
		},
		pending: make(map[int64]chan response),
		readErr: make(chan error, 1),
	}
}

func (c *Client) Connect(ctx context.Context, debugPort int, targetHint string) error {
	tab, err := c.waitTargetTab(ctx, debugPort, targetHint)
	if err != nil {
		return err
	}

	conn, _, err := websocket.DefaultDialer.DialContext(ctx, tab.WebSocketDebuggerURL, nil)
	if err != nil {
		return fmt.Errorf("dial cdp websocket: %w", err)
	}
	c.conn = conn
	c.currentTab = tab

	go c.readLoop()

	for _, method := range []string{"Runtime.enable", "Network.enable", "DOMStorage.enable", "Page.enable"} {
		if _, err := c.Call(ctx, method, map[string]any{}); err != nil {
			return fmt.Errorf("enable %s: %w", method, err)
		}
	}

	c.logger.Info("cdp", "CDP connected", "tab_id", tab.ID, "url", tab.URL)
	return nil
}

func (c *Client) Close() error {
	if c.conn == nil {
		return nil
	}
	return c.conn.Close()
}

func (c *Client) CurrentTab() Tab {
	return c.currentTab
}

func (c *Client) EvaluateValue(ctx context.Context, expression string) (any, error) {
	raw, err := c.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    expression,
		"returnByValue": true,
		"awaitPromise":  true,
	})
	if err != nil {
		return nil, err
	}

	var result evaluateResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("decode evaluate result: %w", err)
	}
	return result.Result.Value, nil
}

func (c *Client) EvaluateString(ctx context.Context, expression string) (string, error) {
	value, err := c.EvaluateValue(ctx, expression)
	if err != nil {
		return "", err
	}
	switch v := value.(type) {
	case string:
		return v, nil
	case nil:
		return "", nil
	default:
		encoded, _ := json.Marshal(v)
		return string(encoded), nil
	}
}

func (c *Client) GetCookies(ctx context.Context) (map[string]string, error) {
	raw, err := c.Call(ctx, "Network.getCookies", map[string]any{})
	if err != nil {
		return nil, err
	}

	var result cookiesResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, fmt.Errorf("decode cookies result: %w", err)
	}

	cookies := make(map[string]string, len(result.Cookies))
	for _, cookie := range result.Cookies {
		cookies[cookie.Name] = cookie.Value
	}
	return cookies, nil
}

func (c *Client) GetLocalStorage(ctx context.Context) (map[string]string, error) {
	value, err := c.EvaluateString(ctx, "JSON.stringify(Object.fromEntries(Object.entries(localStorage)))")
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(value) == "" {
		return map[string]string{}, nil
	}

	storage := map[string]string{}
	if err := json.Unmarshal([]byte(value), &storage); err != nil {
		return nil, fmt.Errorf("decode localStorage: %w", err)
	}
	return storage, nil
}

func (c *Client) GetPageContext(ctx context.Context) (PageContext, error) {
	value, err := c.EvaluateValue(ctx, pageContextExpression)
	if err != nil {
		return PageContext{}, err
	}
	if value == nil {
		return PageContext{}, nil
	}

	var pageContext PageContext
	if err := remarshalValue(value, &pageContext); err != nil {
		return PageContext{}, fmt.Errorf("decode page context: %w", err)
	}
	return pageContext, nil
}

func (c *Client) GetDiscordSessionSecrets(ctx context.Context) (string, string, error) {
	authToken, err := c.EvaluateString(ctx, discordAuthTokenExpression)
	if err != nil {
		return "", "", fmt.Errorf("evaluate Discord auth token: %w", err)
	}

	superProperties, err := c.EvaluateString(ctx, discordSuperPropertiesExpression)
	if err != nil {
		return strings.TrimSpace(authToken), "", fmt.Errorf("evaluate Discord super properties: %w", err)
	}

	return strings.TrimSpace(authToken), normalizeDiscordSuperProperties(superProperties), nil
}

func (c *Client) GetDiscordRuntimeSnapshot(ctx context.Context) (DiscordRuntimeSnapshot, error) {
	value, err := c.EvaluateValue(ctx, discordRuntimeSnapshotExpression)
	if err != nil {
		return DiscordRuntimeSnapshot{}, fmt.Errorf("evaluate Discord runtime snapshot: %w", err)
	}
	if value == nil {
		return DiscordRuntimeSnapshot{}, nil
	}

	var snapshot DiscordRuntimeSnapshot
	if err := remarshalValue(value, &snapshot); err != nil {
		return DiscordRuntimeSnapshot{}, fmt.Errorf("decode Discord runtime snapshot: %w", err)
	}
	return snapshot, nil
}

func (c *Client) Navigate(ctx context.Context, targetURL string) error {
	targetURL = strings.TrimSpace(targetURL)
	if targetURL == "" {
		return fmt.Errorf("target url is required")
	}
	if _, err := c.Call(ctx, "Page.navigate", map[string]any{"url": targetURL}); err != nil {
		return fmt.Errorf("navigate to %s: %w", targetURL, err)
	}
	return nil
}

func (c *Client) BringToFront(ctx context.Context) error {
	if _, err := c.Call(ctx, "Page.bringToFront", map[string]any{}); err != nil {
		return fmt.Errorf("bring tab to front: %w", err)
	}
	_, _ = c.Call(ctx, "Runtime.evaluate", map[string]any{
		"expression":    `(() => { try { window.focus(); return typeof document.hasFocus === "function" ? document.hasFocus() : true; } catch (error) { return false; } })()`,
		"returnByValue": true,
		"awaitPromise":  true,
	})
	return nil
}

func (c *Client) Reload(ctx context.Context, ignoreCache bool) error {
	if _, err := c.Call(ctx, "Page.reload", map[string]any{
		"ignoreCache": ignoreCache,
	}); err != nil {
		return fmt.Errorf("reload page: %w", err)
	}
	return nil
}

func (c *Client) Call(ctx context.Context, method string, params map[string]any) (json.RawMessage, error) {
	if c.conn == nil {
		return nil, fmt.Errorf("cdp connection is not established")
	}

	id := atomic.AddInt64(&c.nextID, 1)
	respCh := make(chan response, 1)

	c.pendingMu.Lock()
	c.pending[id] = respCh
	c.pendingMu.Unlock()

	payload := map[string]any{
		"id":     id,
		"method": method,
		"params": params,
	}

	c.writeMu.Lock()
	err := c.conn.WriteJSON(payload)
	c.writeMu.Unlock()
	if err != nil {
		c.dropPending(id)
		return nil, fmt.Errorf("write cdp request: %w", err)
	}

	select {
	case resp := <-respCh:
		if resp.Error != nil {
			return nil, fmt.Errorf("cdp %s failed: %s", method, resp.Error.Message)
		}
		return resp.Result, nil
	case err := <-c.readErr:
		c.dropPending(id)
		return nil, err
	case <-ctx.Done():
		c.dropPending(id)
		return nil, ctx.Err()
	}
}

func (c *Client) readLoop() {
	for {
		_, data, err := c.conn.ReadMessage()
		if err != nil {
			select {
			case c.readErr <- fmt.Errorf("read cdp message: %w", err):
			default:
			}
			return
		}

		var resp response
		if err := json.Unmarshal(data, &resp); err != nil {
			c.logger.Warn("cdp", "failed to decode CDP message", "error", err.Error())
			continue
		}
		if resp.ID == 0 {
			continue
		}

		c.pendingMu.Lock()
		ch := c.pending[resp.ID]
		delete(c.pending, resp.ID)
		c.pendingMu.Unlock()

		if ch != nil {
			ch <- resp
		}
	}
}

func (c *Client) waitTargetTab(ctx context.Context, debugPort int, targetHint string) (Tab, error) {
	deadline := time.Now().Add(45 * time.Second)
	for {
		tabs, err := c.listTabs(debugPort)
		if err == nil {
			for _, tab := range tabs {
				if tab.Type != "page" || tab.WebSocketDebuggerURL == "" {
					continue
				}
				if targetHint == "" || strings.Contains(strings.ToLower(tab.URL), strings.ToLower(targetHint)) {
					return tab, nil
				}
			}
		}

		if time.Now().After(deadline) {
			if err != nil {
				return Tab{}, fmt.Errorf("find target tab: %w", err)
			}
			return Tab{}, fmt.Errorf("target tab containing %q not found", targetHint)
		}

		select {
		case <-ctx.Done():
			return Tab{}, ctx.Err()
		case <-time.After(1500 * time.Millisecond):
		}
	}
}

func (c *Client) listTabs(debugPort int) ([]Tab, error) {
	endpoint := fmt.Sprintf("http://127.0.0.1:%d/json/list", debugPort)
	resp, err := c.httpClient.Get(endpoint)
	if err != nil {
		return nil, fmt.Errorf("list tabs: %w", err)
	}
	defer resp.Body.Close()

	var tabs []Tab
	if err := json.NewDecoder(resp.Body).Decode(&tabs); err != nil {
		return nil, fmt.Errorf("decode tab list: %w", err)
	}
	return tabs, nil
}

func (c *Client) dropPending(id int64) {
	c.pendingMu.Lock()
	delete(c.pending, id)
	c.pendingMu.Unlock()
}

func normalizeDiscordSuperProperties(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}

	payload, err := decodeDiscordSuperProperties(trimmed)
	if err != nil {
		return ""
	}
	if !hasRequiredDiscordSuperPropertiesKeys(payload) {
		return ""
	}
	return trimmed
}

func decodeDiscordSuperProperties(encoded string) (map[string]any, error) {
	decoded, err := decodeBase64(encoded)
	if err != nil {
		return nil, err
	}

	var payload map[string]any
	if err := json.Unmarshal(decoded, &payload); err != nil {
		return nil, err
	}
	return payload, nil
}

func decodeBase64(encoded string) ([]byte, error) {
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	var lastErr error
	for _, encoding := range encodings {
		decoded, err := encoding.DecodeString(encoded)
		if err == nil {
			return decoded, nil
		}
		lastErr = err
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("unsupported base64 payload")
	}
	return nil, lastErr
}

func hasRequiredDiscordSuperPropertiesKeys(payload map[string]any) bool {
	if len(payload) == 0 {
		return false
	}

	browser, browserOK := payload["browser"].(string)
	osName, osOK := payload["os"].(string)
	if !browserOK || strings.TrimSpace(browser) == "" || !osOK || strings.TrimSpace(osName) == "" {
		return false
	}

	_, hasBuildNumber := payload["client_build_number"]
	return hasBuildNumber
}

func remarshalValue(value any, target any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}
