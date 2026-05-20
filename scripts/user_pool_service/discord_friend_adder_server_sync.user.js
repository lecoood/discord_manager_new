// ==UserScript==
// @name         Discord Friend Adder (Server Sync)
// @namespace    https://discord.com/
// @version      3.1.0
// @description  Discord 自动加好友脚本，支持服务器用户池和多窗口状态面板。
// @author       Codex
// @match        https://discord.com/*
// @grant        GM_addStyle
// @grant        GM_getValue
// @grant        GM_setValue
// @grant        GM_xmlhttpRequest
// @connect      119.45.194.30
// @connect      127.0.0.1
// @run-at       document-idle
// @noframes
// ==/UserScript==

(function () {
    'use strict';

    const CONFIG = {
        panelTitle: 'Friend Adder v3',
        remoteServerUrl: 'http://119.45.194.30:8080',
        localRelayUrl: 'http://127.0.0.1:28080',
        requestTimeoutMs: 15000,
        defaultIntervalMinutes: 120,
        defaultRandomMinutes: 30,
        defaultDailyLimit: 5,
        storagePrefix: 'dfa_v3_',
        windowHeartbeatMs: 5000,
        windowStaleMs: 20000,
        windowReportPath: '/windows/report',
        windowRemovePath: '/windows/remove',
        windowReportDebounceMs: 800,
    };

    const STORAGE_KEYS = {
        interval: `${CONFIG.storagePrefix}interval`,
        randomMinutes: `${CONFIG.storagePrefix}randomMinutes`,
        dailyLimit: `${CONFIG.storagePrefix}dailyLimit`,
        todayDate: `${CONFIG.storagePrefix}todayDate`,
        todayCount: `${CONFIG.storagePrefix}todayCount`,
        windowSnapshotPrefix: `${CONFIG.storagePrefix}window_snapshot_`,
    };

    const STYLE = `
        #dfa-container {
            position: fixed;
            top: 12px;
            right: 12px;
            width: 340px;
            max-height: calc(100vh - 24px);
            z-index: 2147483646;
            background: #1f2228;
            color: #f2f3f5;
            border: 1px solid #2f333c;
            border-radius: 12px;
            box-shadow: 0 20px 48px rgba(0, 0, 0, 0.35);
            font-family: "gg sans", "Noto Sans SC", "Microsoft YaHei", sans-serif;
            font-size: 12px;
            overflow: hidden;
        }
        #dfa-container * {
            box-sizing: border-box;
        }
        #dfa-header {
            display: flex;
            justify-content: space-between;
            align-items: center;
            padding: 10px 12px;
            background: linear-gradient(135deg, #20232a, #17191f);
            border-bottom: 1px solid #2f333c;
        }
        #dfa-title {
            font-size: 13px;
            font-weight: 700;
        }
        #dfa-status-badge {
            font-size: 11px;
            padding: 4px 8px;
            border-radius: 999px;
            background: rgba(250, 166, 26, 0.18);
            color: #f5c451;
        }
        #dfa-status-badge.connected {
            background: rgba(59, 165, 92, 0.18);
            color: #57d983;
        }
        #dfa-status-badge.error {
            background: rgba(237, 66, 69, 0.18);
            color: #ff7b7f;
        }
        #dfa-body {
            padding: 12px;
            max-height: calc(100vh - 76px);
            overflow-y: auto;
        }
        #dfa-body::-webkit-scrollbar {
            width: 8px;
        }
        #dfa-body::-webkit-scrollbar-thumb {
            background: #2b313b;
            border-radius: 999px;
        }
        .dfa-grid {
            display: grid;
            grid-template-columns: repeat(2, minmax(0, 1fr));
            gap: 8px;
            margin-bottom: 10px;
        }
        .dfa-stat {
            background: #2a2e36;
            border-radius: 8px;
            padding: 8px;
            text-align: center;
        }
        .dfa-stat-value {
            font-size: 18px;
            font-weight: 700;
            color: #7aa2ff;
        }
        .dfa-stat-label {
            margin-top: 2px;
            font-size: 11px;
            color: #a8adbb;
        }
        .dfa-label {
            margin-bottom: 4px;
            color: #a8adbb;
            font-size: 11px;
        }
        .dfa-row {
            display: flex;
            gap: 8px;
            margin-bottom: 10px;
        }
        .dfa-input {
            width: 100%;
            padding: 8px 10px;
            border: 1px solid #3a404c;
            border-radius: 8px;
            background: #16181d;
            color: #f2f3f5;
            outline: none;
        }
        .dfa-input:focus {
            border-color: #7aa2ff;
        }
        .dfa-btn {
            flex: 1;
            padding: 8px 10px;
            border: 0;
            border-radius: 8px;
            cursor: pointer;
            color: #f2f3f5;
            font-weight: 600;
            transition: transform 0.12s ease, opacity 0.12s ease;
        }
        .dfa-btn:hover {
            opacity: 0.92;
        }
        .dfa-btn:active {
            transform: translateY(1px);
        }
        .dfa-btn:disabled {
            opacity: 0.5;
            cursor: not-allowed;
        }
        .dfa-btn-primary {
            background: #5865f2;
        }
        .dfa-btn-success {
            background: #2f9e5b;
        }
        .dfa-btn-danger {
            background: #d4474f;
        }
        .dfa-btn-secondary {
            background: #3b404c;
        }
        #dfa-server-line,
        #dfa-run-line,
        #dfa-window-line {
            margin-bottom: 10px;
            padding: 8px 10px;
            border-radius: 8px;
            background: #262a32;
            line-height: 1.5;
            word-break: break-word;
        }
        .dfa-section-title {
            margin: 12px 0 8px;
            font-size: 11px;
            font-weight: 700;
            color: #a8adbb;
            text-transform: uppercase;
            letter-spacing: 0.04em;
        }
        #dfa-window-list {
            display: flex;
            flex-direction: column;
            gap: 8px;
            margin-bottom: 12px;
        }
        .dfa-window-empty {
            padding: 10px;
            border-radius: 8px;
            background: #17191f;
            color: #8f96a3;
            line-height: 1.5;
        }
        .dfa-window-card {
            padding: 10px;
            border-radius: 10px;
            background: #17191f;
            border: 1px solid #2a3038;
        }
        .dfa-window-card-self {
            border-color: #5865f2;
            box-shadow: inset 0 0 0 1px rgba(88, 101, 242, 0.25);
        }
        .dfa-window-head {
            display: flex;
            justify-content: space-between;
            align-items: center;
            gap: 8px;
            margin-bottom: 8px;
        }
        .dfa-window-name {
            font-size: 12px;
            font-weight: 700;
            color: #f2f3f5;
        }
        .dfa-window-badge {
            flex: none;
            padding: 2px 8px;
            border-radius: 999px;
            font-size: 10px;
            font-weight: 700;
        }
        .dfa-window-badge.running {
            background: rgba(59, 165, 92, 0.18);
            color: #57d983;
        }
        .dfa-window-badge.idle {
            background: rgba(125, 133, 151, 0.18);
            color: #b4bac7;
        }
        .dfa-window-badge.error {
            background: rgba(237, 66, 69, 0.18);
            color: #ff7b7f;
        }
        .dfa-window-meta {
            margin-bottom: 4px;
            color: #a8adbb;
            line-height: 1.45;
            word-break: break-word;
        }
        .dfa-window-log {
            margin-top: 8px;
            padding-top: 8px;
            border-top: 1px solid #262c35;
            color: #d8dbe2;
            line-height: 1.45;
            word-break: break-word;
        }
        #dfa-log {
            height: 180px;
            overflow-y: auto;
            padding: 8px;
            border-radius: 8px;
            background: #13151a;
            border: 1px solid #2f333c;
        }
        .dfa-log-entry {
            margin-bottom: 8px;
            line-height: 1.45;
            word-break: break-word;
        }
        .dfa-log-entry:last-child {
            margin-bottom: 0;
        }
        .dfa-log-time {
            color: #868c98;
            margin-right: 6px;
        }
        .dfa-log-info {
            color: #aeb6c4;
        }
        .dfa-log-success {
            color: #57d983;
        }
        .dfa-log-warning {
            color: #f5c451;
        }
        .dfa-log-error {
            color: #ff7b7f;
        }
    `;

    function sleep(ms) {
        return new Promise((resolve) => setTimeout(resolve, ms));
    }

    function todayKey() {
        return new Date().toISOString().slice(0, 10);
    }

    class DiscordFriendAdder {
        constructor() {
            this.intervalMinutes = this.loadNumber(STORAGE_KEYS.interval, CONFIG.defaultIntervalMinutes);
            this.randomMinutes = this.loadNumber(STORAGE_KEYS.randomMinutes, CONFIG.defaultRandomMinutes);
            this.dailyLimit = this.loadNumber(STORAGE_KEYS.dailyLimit, CONFIG.defaultDailyLimit);
            this.todayCount = 0;
            this.serverConnected = false;
            this.serverTotalUsers = 0;
            this.activeServerUrl = '';
            this.isRunning = false;
            this.timerId = null;
            this.windowSyncTimerId = null;
            this.windowReportTimerId = null;
            this.windowReportInFlight = false;
            this.windowReportQueued = false;
            this.currentUser = '';
            this.logs = [];
            this.windowSnapshots = [];
            this.lastRunLine = '待命';
            this.lastServerLine = '未连接';
            this.windowId = this.createWindowId();
            this.windowLabel = `窗口 ${this.windowId.slice(-6).toUpperCase()}`;
            this.storageListener = null;
            this.pageHideListener = null;

            this.resetDailyCounterIfNeeded();
            this.render();
            this.bind();
            this.setupWindowSync();
            this.refreshStats();
            this.renderLogs();
            this.checkServerConnection();
        }

        loadNumber(key, fallback) {
            const raw = Number(GM_getValue(key, fallback));
            return Number.isFinite(raw) ? raw : fallback;
        }

        saveNumber(key, value) {
            GM_setValue(key, Number(value) || 0);
        }

        resetDailyCounterIfNeeded() {
            const currentDate = todayKey();
            const storedDate = GM_getValue(STORAGE_KEYS.todayDate, '');
            if (storedDate !== currentDate) {
                GM_setValue(STORAGE_KEYS.todayDate, currentDate);
                GM_setValue(STORAGE_KEYS.todayCount, 0);
            }
            this.todayCount = Number(GM_getValue(STORAGE_KEYS.todayCount, 0)) || 0;
        }

        saveTodayCount() {
            GM_setValue(STORAGE_KEYS.todayDate, todayKey());
            GM_setValue(STORAGE_KEYS.todayCount, this.todayCount);
        }

        createWindowId() {
            if (window.crypto && typeof window.crypto.randomUUID === 'function') {
                return `win_${window.crypto.randomUUID()}`;
            }
            return `win_${Math.random().toString(36).slice(2)}${Date.now().toString(36)}`;
        }

        getWindowSnapshotKey(windowId = this.windowId) {
            return `${STORAGE_KEYS.windowSnapshotPrefix}${windowId}`;
        }

        nowIso() {
            return new Date().toISOString();
        }

        extractAccountLabel() {
            const selectors = [
                '[class*="accountProfileCard"] [class*="userTag"]',
                '[class*="accountProfileCard"] [class*="nameTag"]',
                '[class*="panels"] [class*="userTag"]',
                '[class*="panels"] [class*="nameTag"]',
                '[aria-label*="Account"] [class*="nameTag"]',
                '[aria-label*="账户"] [class*="nameTag"]',
            ];

            for (const selector of selectors) {
                const node = document.querySelector(selector);
                const text = (node && node.textContent ? node.textContent : '').trim().replace(/\s+/g, ' ');
                if (text) {
                    return text;
                }
            }

            return '未识别账号';
        }

        extractRouteLabel() {
            const title = document.title.replace(/\s*\|\s*Discord\s*$/i, '').trim();
            const path = location.pathname || '/';

            if (path === '/app') {
                return title || 'Discord 应用页';
            }
            if (path === '/channels/@me') {
                return title || '私信页';
            }
            if (path.startsWith('/channels/')) {
                return title || path;
            }
            return title ? `${title} · ${path}` : path;
        }

        getLatestLogEntry() {
            return this.logs.length ? this.logs[this.logs.length - 1] : null;
        }

        getWindowStateLabel(snapshot) {
            if (snapshot && snapshot.isRunning) {
                return { label: '运行中', className: 'running' };
            }
            if (snapshot && snapshot.latestLogType === 'error') {
                return { label: '异常', className: 'error' };
            }
            return { label: '空闲', className: 'idle' };
        }

        buildWindowSnapshot() {
            const latestLog = this.getLatestLogEntry();
            return {
                windowId: this.windowId,
                windowLabel: this.windowLabel,
                accountLabel: this.extractAccountLabel(),
                routeLabel: this.extractRouteLabel(),
                poolCount: this.serverTotalUsers,
                todayCount: this.todayCount,
                dailyLimit: this.dailyLimit,
                currentUser: this.currentUser,
                isRunning: this.isRunning,
                serverConnected: this.serverConnected,
                activeServerUrl: this.activeServerUrl,
                runLine: this.lastRunLine,
                serverLine: this.lastServerLine,
                latestLog: latestLog ? latestLog.message : '',
                latestLogType: latestLog ? latestLog.type : 'info',
                updatedAt: this.nowIso(),
                version: '3.1.0',
            };
        }

        parseWindowSnapshot(raw) {
            if (!raw) {
                return null;
            }

            try {
                const snapshot = typeof raw === 'string' ? JSON.parse(raw) : raw;
                if (!snapshot || !snapshot.windowId) {
                    return null;
                }
                return snapshot;
            } catch (error) {
                return null;
            }
        }

        cleanupStaleWindowSnapshots() {
            try {
                const keys = [];
                const now = Date.now();

                for (let index = 0; index < localStorage.length; index += 1) {
                    const key = localStorage.key(index);
                    if (key && key.startsWith(STORAGE_KEYS.windowSnapshotPrefix)) {
                        keys.push(key);
                    }
                }

                for (const key of keys) {
                    const snapshot = this.parseWindowSnapshot(localStorage.getItem(key));
                    const updatedAt = snapshot ? Date.parse(snapshot.updatedAt || '') : Number.NaN;
                    if (!snapshot || !Number.isFinite(updatedAt) || now - updatedAt > CONFIG.windowStaleMs) {
                        localStorage.removeItem(key);
                    }
                }
            } catch (error) {
                this.windowSnapshots = [];
            }
        }

        loadWindowSnapshots() {
            try {
                this.cleanupStaleWindowSnapshots();
                const snapshots = [];

                for (let index = 0; index < localStorage.length; index += 1) {
                    const key = localStorage.key(index);
                    if (!key || !key.startsWith(STORAGE_KEYS.windowSnapshotPrefix)) {
                        continue;
                    }

                    const snapshot = this.parseWindowSnapshot(localStorage.getItem(key));
                    if (snapshot) {
                        snapshots.push(snapshot);
                    }
                }

                snapshots.sort((left, right) => {
                    if (left.windowId === this.windowId && right.windowId !== this.windowId) {
                        return -1;
                    }
                    if (right.windowId === this.windowId && left.windowId !== this.windowId) {
                        return 1;
                    }
                    if (left.isRunning !== right.isRunning) {
                        return left.isRunning ? -1 : 1;
                    }
                    return Date.parse(right.updatedAt || '') - Date.parse(left.updatedAt || '');
                });

                this.windowSnapshots = snapshots;
                return snapshots;
            } catch (error) {
                this.windowSnapshots = [];
                return [];
            }
        }

        renderWindowConsole() {
            if (!this.el || !this.el.windowList) {
                return;
            }

            const snapshots = this.loadWindowSnapshots();
            const runningCount = snapshots.filter((snapshot) => snapshot.isRunning).length;

            this.el.windowCount.textContent = String(snapshots.length);
            this.el.runningWindowCount.textContent = String(runningCount);
            this.el.windowLine.textContent = `已发现 ${snapshots.length} 个窗口，${runningCount} 个运行中。仅展示状态，不远程下发任务。`;

            if (!snapshots.length) {
                this.el.windowList.innerHTML = '<div class="dfa-window-empty">当前还没有窗口上报状态。</div>';
                return;
            }

            this.el.windowList.innerHTML = snapshots
                .map((snapshot) => {
                    const state = this.getWindowStateLabel(snapshot);
                    const isSelf = snapshot.windowId === this.windowId;
                    const updatedAt = Date.parse(snapshot.updatedAt || '');
                    const updatedText = Number.isFinite(updatedAt)
                        ? new Date(updatedAt).toLocaleTimeString('zh-CN', { hour12: false })
                        : '未知';
                    const currentUser = snapshot.currentUser || '无';
                    const latestLog = snapshot.latestLog || snapshot.runLine || '暂无日志';

                    return `
                        <div class="dfa-window-card${isSelf ? ' dfa-window-card-self' : ''}">
                            <div class="dfa-window-head">
                                <div class="dfa-window-name">${this.escapeHtml(snapshot.windowLabel)}${isSelf ? ' · 当前窗口' : ''}</div>
                                <div class="dfa-window-badge ${state.className}">${state.label}</div>
                            </div>
                            <div class="dfa-window-meta">账号：${this.escapeHtml(snapshot.accountLabel || '未识别账号')}</div>
                            <div class="dfa-window-meta">页面：${this.escapeHtml(snapshot.routeLabel || '/')}</div>
                            <div class="dfa-window-meta">用户池：${this.escapeHtml(String(snapshot.poolCount || 0))} · 今日：${this.escapeHtml(String(snapshot.todayCount || 0))}/${this.escapeHtml(String(snapshot.dailyLimit || 0))}</div>
                            <div class="dfa-window-meta">当前用户：${this.escapeHtml(currentUser)} · 更新时间：${this.escapeHtml(updatedText)}</div>
                            <div class="dfa-window-log">${this.escapeHtml(latestLog)}</div>
                        </div>
                    `;
                })
                .join('');
        }

        async requestRemote(path, options = {}) {
            if (typeof GM_xmlhttpRequest === 'function') {
                return this.requestByGM(CONFIG.remoteServerUrl, path, options);
            }
            return this.requestByFetch(CONFIG.remoteServerUrl, path, options);
        }

        scheduleServerWindowReport(immediate = false) {
            if (this.windowReportTimerId) {
                return;
            }

            const delayMs = immediate ? 0 : CONFIG.windowReportDebounceMs;
            this.windowReportTimerId = window.setTimeout(() => {
                this.windowReportTimerId = null;
                this.reportWindowState().catch(() => {});
            }, delayMs);
        }

        async reportWindowState() {
            if (this.windowReportInFlight) {
                this.windowReportQueued = true;
                return;
            }

            this.windowReportInFlight = true;
            try {
                await this.requestRemote(CONFIG.windowReportPath, {
                    method: 'POST',
                    body: this.buildWindowSnapshot(),
                });
            } catch (error) {
                return;
            } finally {
                this.windowReportInFlight = false;
            }

            if (this.windowReportQueued) {
                this.windowReportQueued = false;
                this.scheduleServerWindowReport(true);
            }
        }

        reportWindowClosed() {
            try {
                if (typeof navigator.sendBeacon !== 'function') {
                    return;
                }
                const payload = JSON.stringify({ windowId: this.windowId });
                const blob = new Blob([payload], { type: 'application/json' });
                navigator.sendBeacon(`${CONFIG.remoteServerUrl}${CONFIG.windowRemovePath}`, blob);
            } catch (error) {
                return;
            }
        }

        syncWindowState() {
            try {
                localStorage.setItem(this.getWindowSnapshotKey(), JSON.stringify(this.buildWindowSnapshot()));
            } catch (error) {
                return;
            }

            this.renderWindowConsole();
            this.scheduleServerWindowReport();
        }

        removeWindowSnapshot() {
            try {
                localStorage.removeItem(this.getWindowSnapshotKey());
            } catch (error) {
                return;
            }

            this.renderWindowConsole();
        }

        setupWindowSync() {
            this.syncWindowState();

            this.windowSyncTimerId = window.setInterval(() => {
                this.syncWindowState();
            }, CONFIG.windowHeartbeatMs);

            this.storageListener = (event) => {
                if (!event.key || event.key.startsWith(STORAGE_KEYS.windowSnapshotPrefix)) {
                    this.renderWindowConsole();
                }
            };
            window.addEventListener('storage', this.storageListener);

            this.pageHideListener = () => {
                window.clearInterval(this.windowSyncTimerId);
                if (this.windowReportTimerId) {
                    window.clearTimeout(this.windowReportTimerId);
                    this.windowReportTimerId = null;
                }
                this.reportWindowClosed();
                this.removeWindowSnapshot();
            };
            window.addEventListener('beforeunload', this.pageHideListener);
            window.addEventListener('pagehide', this.pageHideListener);
        }

        render() {
            GM_addStyle(STYLE);

            const existing = document.getElementById('dfa-container');
            if (existing) {
                existing.remove();
            }

            const container = document.createElement('div');
            container.id = 'dfa-container';
            container.innerHTML = `
                <div id="dfa-header">
                    <div id="dfa-title">${CONFIG.panelTitle}</div>
                    <div id="dfa-status-badge">检查中</div>
                </div>
                <div id="dfa-body">
                    <div class="dfa-grid">
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-pool-count">0</div>
                            <div class="dfa-stat-label">用户池</div>
                        </div>
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-today-count">0</div>
                            <div class="dfa-stat-label">今日成功</div>
                        </div>
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-limit-count">0</div>
                            <div class="dfa-stat-label">每日上限</div>
                        </div>
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-run-state">已停止</div>
                            <div class="dfa-stat-label">运行状态</div>
                        </div>
                    </div>

                    <div id="dfa-server-line">服务器：未连接</div>
                    <div id="dfa-run-line">状态：待命</div>

                    <div class="dfa-row">
                        <button class="dfa-btn dfa-btn-primary" id="dfa-refresh-btn">刷新服务器</button>
                        <button class="dfa-btn dfa-btn-secondary" id="dfa-pop-btn">获取一个</button>
                    </div>

                    <div class="dfa-label">间隔分钟 / 随机浮动</div>
                    <div class="dfa-row">
                        <input class="dfa-input" id="dfa-interval-input" type="number" min="1" max="1440" value="${this.intervalMinutes}">
                        <input class="dfa-input" id="dfa-random-input" type="number" min="0" max="120" value="${this.randomMinutes}">
                    </div>

                    <div class="dfa-label">每日上限</div>
                    <div class="dfa-row">
                        <input class="dfa-input" id="dfa-limit-input" type="number" min="1" max="100" value="${this.dailyLimit}">
                    </div>

                    <div class="dfa-row">
                        <button class="dfa-btn dfa-btn-success" id="dfa-start-btn">开始</button>
                        <button class="dfa-btn dfa-btn-danger" id="dfa-stop-btn" disabled>停止</button>
                    </div>

                    <div class="dfa-row">
                        <button class="dfa-btn dfa-btn-secondary" id="dfa-clear-log-btn">清空日志</button>
                    </div>

                    <div class="dfa-section-title">多窗口状态</div>
                    <div class="dfa-grid">
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-window-count">0</div>
                            <div class="dfa-stat-label">窗口总数</div>
                        </div>
                        <div class="dfa-stat">
                            <div class="dfa-stat-value" id="dfa-running-window-count">0</div>
                            <div class="dfa-stat-label">运行中窗口</div>
                        </div>
                    </div>
                    <div id="dfa-window-line">仅展示各窗口状态，不远程下发任务。</div>
                    <div id="dfa-window-list"></div>

                    <div class="dfa-section-title">运行日志</div>
                    <div id="dfa-log"></div>
                </div>
            `;

            document.body.appendChild(container);

            this.el = {
                container,
                badge: container.querySelector('#dfa-status-badge'),
                poolCount: container.querySelector('#dfa-pool-count'),
                todayCount: container.querySelector('#dfa-today-count'),
                limitCount: container.querySelector('#dfa-limit-count'),
                runState: container.querySelector('#dfa-run-state'),
                serverLine: container.querySelector('#dfa-server-line'),
                runLine: container.querySelector('#dfa-run-line'),
                refreshBtn: container.querySelector('#dfa-refresh-btn'),
                popBtn: container.querySelector('#dfa-pop-btn'),
                intervalInput: container.querySelector('#dfa-interval-input'),
                randomInput: container.querySelector('#dfa-random-input'),
                limitInput: container.querySelector('#dfa-limit-input'),
                startBtn: container.querySelector('#dfa-start-btn'),
                stopBtn: container.querySelector('#dfa-stop-btn'),
                clearLogBtn: container.querySelector('#dfa-clear-log-btn'),
                windowCount: container.querySelector('#dfa-window-count'),
                runningWindowCount: container.querySelector('#dfa-running-window-count'),
                windowLine: container.querySelector('#dfa-window-line'),
                windowList: container.querySelector('#dfa-window-list'),
                log: container.querySelector('#dfa-log'),
            };
        }

        bind() {
            this.el.refreshBtn.addEventListener('click', () => {
                this.checkServerConnection(true);
            });

            this.el.popBtn.addEventListener('click', async () => {
                try {
                    const user = await this.popUser();
                    if (user) {
                        this.addLog('success', `手动获取用户成功：${user}`);
                    }
                } catch (error) {
                    this.addLog('error', `手动获取用户失败：${error.message}`);
                }
            });

            this.el.startBtn.addEventListener('click', () => {
                this.start();
            });

            this.el.stopBtn.addEventListener('click', () => {
                this.stop('已停止');
            });

            this.el.clearLogBtn.addEventListener('click', () => {
                this.logs = [];
                this.renderLogs();
                this.syncWindowState();
            });

            this.el.intervalInput.addEventListener('change', () => {
                this.intervalMinutes = Math.max(1, Number(this.el.intervalInput.value) || CONFIG.defaultIntervalMinutes);
                this.saveNumber(STORAGE_KEYS.interval, this.intervalMinutes);
                this.refreshStats();
            });

            this.el.randomInput.addEventListener('change', () => {
                this.randomMinutes = Math.max(0, Number(this.el.randomInput.value) || 0);
                this.saveNumber(STORAGE_KEYS.randomMinutes, this.randomMinutes);
                this.refreshStats();
            });

            this.el.limitInput.addEventListener('change', () => {
                this.dailyLimit = Math.max(1, Number(this.el.limitInput.value) || CONFIG.defaultDailyLimit);
                this.saveNumber(STORAGE_KEYS.dailyLimit, this.dailyLimit);
                this.refreshStats();
            });
        }

        setRunLine(text) {
            this.lastRunLine = text;
            this.el.runLine.textContent = `状态：${text}`;
            this.syncWindowState();
        }

        setServerLine(text) {
            this.lastServerLine = text;
            this.el.serverLine.textContent = `服务器：${text}`;
            this.syncWindowState();
        }

        setBadge(mode, text) {
            this.el.badge.className = '';
            if (mode === 'connected') {
                this.el.badge.classList.add('connected');
            } else if (mode === 'error') {
                this.el.badge.classList.add('error');
            }
            this.el.badge.textContent = text;
        }

        refreshStats() {
            this.el.poolCount.textContent = String(this.serverTotalUsers);
            this.el.todayCount.textContent = String(this.todayCount);
            this.el.limitCount.textContent = String(this.dailyLimit);
            this.el.runState.textContent = this.isRunning ? '运行中' : '已停止';
            this.el.startBtn.disabled = this.isRunning;
            this.el.stopBtn.disabled = !this.isRunning;
            this.syncWindowState();
        }

        addLog(type, message) {
            const entry = {
                type,
                message,
                time: new Date().toLocaleTimeString('zh-CN', { hour12: false }),
            };
            this.logs.push(entry);
            if (this.logs.length > 200) {
                this.logs.shift();
            }
            this.renderLogs();
            this.syncWindowState();
        }

        renderLogs() {
            if (!this.el || !this.el.log) {
                return;
            }

            if (!this.logs.length) {
                this.el.log.innerHTML = '<div class="dfa-log-entry dfa-log-info"><span class="dfa-log-time">[--:--:--]</span>暂无日志</div>';
                return;
            }

            this.el.log.innerHTML = this.logs
                .map((entry) => {
                    return `
                        <div class="dfa-log-entry dfa-log-${entry.type}">
                            <span class="dfa-log-time">[${this.escapeHtml(entry.time)}]</span>${this.escapeHtml(entry.message)}
                        </div>
                    `;
                })
                .join('');
            this.el.log.scrollTop = this.el.log.scrollHeight;
        }

        escapeHtml(text) {
            return String(text)
                .replace(/&/g, '&amp;')
                .replace(/</g, '&lt;')
                .replace(/>/g, '&gt;')
                .replace(/"/g, '&quot;')
                .replace(/'/g, '&#39;');
        }

        async requestByGM(baseUrl, path, options = {}) {
            return new Promise((resolve, reject) => {
                const headers = { ...(options.headers || {}) };
                const request = {
                    method: options.method || 'GET',
                    url: `${baseUrl}${path}`,
                    headers,
                    timeout: CONFIG.requestTimeoutMs,
                    onload: (response) => {
                        const text = response.responseText || '';
                        let data = {};
                        if (text) {
                            try {
                                data = JSON.parse(text);
                            } catch (error) {
                                data = { message: text };
                            }
                        }
                        resolve({
                            ok: response.status >= 200 && response.status < 300,
                            status: response.status,
                            data,
                        });
                    },
                    onerror: () => reject(new Error(`请求失败：${baseUrl}`)),
                    ontimeout: () => reject(new Error(`请求超时：${baseUrl}`)),
                };

                if (options.body !== undefined) {
                    request.headers['Content-Type'] = 'application/json';
                    request.data = JSON.stringify(options.body);
                }

                GM_xmlhttpRequest(request);
            });
        }

        async requestByFetch(baseUrl, path, options = {}) {
            const response = await fetch(`${baseUrl}${path}`, {
                method: options.method || 'GET',
                headers: options.body !== undefined ? { 'Content-Type': 'application/json' } : undefined,
                body: options.body !== undefined ? JSON.stringify(options.body) : undefined,
            });

            const text = await response.text();
            let data = {};
            if (text) {
                try {
                    data = JSON.parse(text);
                } catch (error) {
                    data = { message: text };
                }
            }

            return {
                ok: response.ok,
                status: response.status,
                data,
            };
        }

        async request(path, options = {}) {
            const candidates = [CONFIG.remoteServerUrl, CONFIG.localRelayUrl];
            const errors = [];

            for (const baseUrl of candidates) {
                try {
                    let response;
                    if (typeof GM_xmlhttpRequest === 'function') {
                        response = await this.requestByGM(baseUrl, path, options);
                    } else if (baseUrl === CONFIG.localRelayUrl) {
                        response = await this.requestByFetch(baseUrl, path, options);
                    } else {
                        continue;
                    }

                    this.activeServerUrl = baseUrl;
                    return response;
                } catch (error) {
                    errors.push(error.message);
                }
            }

            throw new Error(errors.join(' | ') || '没有可用的服务器通道');
        }

        async checkServerConnection(showSuccessLog = false) {
            this.setBadge('', '检查中');
            this.setServerLine('连接检测中');

            try {
                const response = await this.request('/users/count');
                if (!response.ok) {
                    throw new Error(response.data.message || `HTTP ${response.status}`);
                }

                this.serverConnected = true;
                this.serverTotalUsers = Number(response.data.count) || 0;
                this.setBadge('connected', '已连接');
                this.setServerLine(`${this.activeServerUrl} | 剩余 ${this.serverTotalUsers}`);
                this.refreshStats();

                if (showSuccessLog) {
                    this.addLog('success', `服务器连接成功：${this.activeServerUrl}，剩余 ${this.serverTotalUsers}`);
                }
                return true;
            } catch (error) {
                this.serverConnected = false;
                this.serverTotalUsers = 0;
                this.activeServerUrl = '';
                this.setBadge('error', '连接失败');
                this.setServerLine(error.message);
                this.refreshStats();
                this.addLog('error', `服务器连接失败：${error.message}`);
                return false;
            }
        }

        async popUser() {
            if (!this.serverConnected) {
                const connected = await this.checkServerConnection();
                if (!connected) {
                    return null;
                }
            }

            const response = await this.request('/users/pop');
            if (!response.ok) {
                throw new Error(response.data.message || `HTTP ${response.status}`);
            }

            if (!response.data.success) {
                this.serverTotalUsers = Number(response.data.remaining) || 0;
                this.refreshStats();
                this.addLog('warning', response.data.message || '用户池为空');
                return null;
            }

            this.serverTotalUsers = Number(response.data.remaining) || 0;
            this.refreshStats();
            return String(response.data.user || '').trim();
        }

        async returnUser(user) {
            if (!user) {
                return false;
            }

            try {
                const response = await this.request('/users/return', {
                    method: 'POST',
                    body: { user, prepend: false },
                });

                if (!response.ok) {
                    throw new Error(response.data.message || `HTTP ${response.status}`);
                }

                this.serverTotalUsers = Number(response.data.count) || this.serverTotalUsers;
                this.refreshStats();
                return Boolean(response.data.success);
            } catch (error) {
                this.addLog('error', `退回用户失败：${user} | ${error.message}`);
                return false;
            }
        }

        async ensureAddFriendTab() {
            const addFriendText = ['添加好友', '新增好友', 'Add Friend'];
            const tab = [...document.querySelectorAll('a, button, div[role="tab"]')].find((node) => {
                const text = (node.textContent || '').trim();
                return addFriendText.some((keyword) => text === keyword || text.includes(keyword));
            });

            if (tab && typeof tab.click === 'function') {
                tab.click();
                await sleep(600);
            }
        }

        findAddFriendInput() {
            const selectors = [
                'input[placeholder*="Discord username"]',
                'input[placeholder*="Discord 用户名"]',
                'input[placeholder*="用户名"]',
                'input[aria-label*="Discord username"]',
                'input[aria-label*="用户名"]',
            ];

            for (const selector of selectors) {
                const input = document.querySelector(selector);
                if (input) {
                    return input;
                }
            }

            return [...document.querySelectorAll('input')].find((input) => {
                const placeholder = `${input.getAttribute('placeholder') || ''} ${input.getAttribute('aria-label') || ''}`;
                return /username|discord|用户名/i.test(placeholder);
            }) || null;
        }

        async fillInput(input, value) {
            input.focus();
            await sleep(120);

            const setter = Object.getOwnPropertyDescriptor(window.HTMLInputElement.prototype, 'value')?.set;
            if (!setter) {
                input.value = value;
            } else {
                setter.call(input, '');
                input.dispatchEvent(new Event('input', { bubbles: true }));
                setter.call(input, value);
            }

            input.dispatchEvent(new Event('input', { bubbles: true }));
            input.dispatchEvent(new Event('change', { bubbles: true }));
            await sleep(300);
        }

        findSubmitButton() {
            return [...document.querySelectorAll('button')].find((button) => {
                const text = (button.textContent || '').trim();
                return /send friend request|发送好友请求|添加好友|发送请求/i.test(text) && !button.disabled;
            }) || null;
        }

        async addFriend(username) {
            await this.ensureAddFriendTab();
            await sleep(300);

            const input = this.findAddFriendInput();
            if (!input) {
                throw new Error('没有找到添加好友输入框，请先切到 Discord 的“添加好友”页面。');
            }

            await this.fillInput(input, username);
            await sleep(600);

            const submitButton = this.findSubmitButton();
            if (!submitButton) {
                throw new Error('没有找到发送好友请求按钮。');
            }

            submitButton.click();
            await sleep(1200);
            return true;
        }

        scheduleNextRun() {
            if (!this.isRunning) {
                return;
            }

            const randomOffset = this.randomMinutes > 0
                ? Math.floor(Math.random() * (this.randomMinutes * 2 + 1)) - this.randomMinutes
                : 0;
            const minutes = Math.max(1, this.intervalMinutes + randomOffset);
            const delayMs = minutes * 60 * 1000;

            this.setRunLine(`等待 ${minutes} 分钟后继续`);
            this.addLog('info', `下一轮将在 ${minutes} 分钟后执行`);

            window.clearTimeout(this.timerId);
            this.timerId = window.setTimeout(() => {
                this.runCycle().catch((error) => {
                    this.addLog('error', `循环异常：${error.message}`);
                    this.scheduleNextRun();
                });
            }, delayMs);
        }

        async runCycle() {
            if (!this.isRunning) {
                return;
            }

            this.resetDailyCounterIfNeeded();
            this.refreshStats();

            if (this.todayCount >= this.dailyLimit) {
                this.setRunLine(`今日上限已到 (${this.todayCount}/${this.dailyLimit})`);
                this.addLog('warning', `今日成功数已达到上限：${this.todayCount}/${this.dailyLimit}`);
                this.stop('今日上限已到');
                return;
            }

            this.setRunLine('正在获取服务器用户');
            let username = '';

            try {
                username = await this.popUser();
                if (!username) {
                    this.setRunLine('用户池为空');
                    this.stop('用户池为空');
                    return;
                }

                this.currentUser = username;
                this.setRunLine(`正在添加：${username}`);
                this.addLog('info', `开始添加好友：${username}`);

                await this.addFriend(username);

                this.todayCount += 1;
                this.saveTodayCount();
                this.refreshStats();
                this.setRunLine(`添加完成：${username}`);
                this.addLog('success', `添加完成：${username}`);
            } catch (error) {
                this.addLog('error', `添加失败：${username || '未获取到用户'} | ${error.message}`);
                if (username) {
                    const returned = await this.returnUser(username);
                    if (returned) {
                        this.addLog('warning', `已将失败用户退回服务器队列：${username}`);
                    } else {
                        this.addLog('error', `失败用户退回服务器也失败：${username}`);
                    }
                }
            } finally {
                this.currentUser = '';
            }

            this.scheduleNextRun();
        }

        async start() {
            if (this.isRunning) {
                return;
            }

            const connected = await this.checkServerConnection();
            if (!connected) {
                return;
            }

            this.isRunning = true;
            this.refreshStats();
            this.addLog('success', '自动添加已启动');
            this.setRunLine('已启动，准备执行');

            this.runCycle().catch((error) => {
                this.addLog('error', `启动失败：${error.message}`);
                this.stop('启动失败');
            });
        }

        stop(reason = '已停止') {
            this.isRunning = false;
            window.clearTimeout(this.timerId);
            this.timerId = null;
            this.refreshStats();
            this.setRunLine(reason);
            this.addLog('info', reason);
        }
    }

    function boot() {
        if (!location.hostname.endsWith('discord.com')) {
            return;
        }

        if (window.__discordFriendAdderV3Loaded) {
            return;
        }
        window.__discordFriendAdderV3Loaded = true;

        new DiscordFriendAdder();
    }

    boot();
})();
