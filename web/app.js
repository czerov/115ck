(() => {
    "use strict";

    const terminalStatuses = new Set(["authorized", "failed", "expired", "canceled"]);
    const elements = {
        serverState: document.querySelector("#serverState"),
        sessionState: document.querySelector("#sessionState"),
        sessionStateText: document.querySelector("#sessionStateText"),
        appSelect: document.querySelector("#appSelect"),
        startButton: document.querySelector("#startButton"),
        startButtonText: document.querySelector("#startButtonText"),
        networkButton: document.querySelector("#networkButton"),
        networkResults: document.querySelector("#networkResults"),
        errorBox: document.querySelector("#errorBox"),
        emptyState: document.querySelector("#emptyState"),
        qrImage: document.querySelector("#qrImage"),
        qrStatus: document.querySelector("#qrStatus"),
        countdown: document.querySelector("#countdown"),
        cookieResult: document.querySelector("#cookieResult"),
        cookieOutput: document.querySelector("#cookieOutput"),
        textTab: document.querySelector("#textTab"),
        jsonTab: document.querySelector("#jsonTab"),
        copyButton: document.querySelector("#copyButton"),
        toast: document.querySelector("#toast")
    };

    const state = {
        session: null,
        pollTimer: null,
        countdownTimer: null,
        format: "text",
        busy: false,
        networkBusy: false
    };

    async function api(path, options = {}) {
        const response = await fetch(path, {
            ...options,
            headers: {"Content-Type": "application/json", ...(options.headers || {})}
        });
        let data;
        try {
            data = await response.json();
        } catch {
            data = {};
        }
        if (!response.ok) {
            throw new Error(data.error || `请求失败（HTTP ${response.status}）`);
        }
        return data;
    }

    async function initialize() {
        try {
            const data = await api("/api/115-cookie/apps");
            elements.appSelect.replaceChildren();
            for (const app of data.apps || []) {
                const option = document.createElement("option");
                option.value = app.value;
                option.textContent = app.label;
                elements.appSelect.append(option);
            }
            if ([...elements.appSelect.options].some((option) => option.value === "alipaymini")) {
                elements.appSelect.value = "alipaymini";
            }
            elements.appSelect.disabled = false;
            elements.startButton.disabled = false;
            elements.networkButton.disabled = false;
            setServerState(true);
        } catch (error) {
            setServerState(false);
            showError(error.message);
        }
    }

    async function startSession() {
        if (state.busy) return;
        stopTimers();
        state.busy = true;
        state.session = null;
        clearError();
        elements.networkResults.classList.add("hidden");
        setControls();
        setSessionState("pending", "正在生成");
        elements.emptyState.classList.remove("hidden");
        elements.emptyState.querySelector("p").textContent = "正在生成二维码";
        elements.qrImage.classList.add("hidden");
        elements.qrStatus.classList.add("hidden");
        elements.cookieResult.classList.add("hidden");
        elements.countdown.textContent = "";

        try {
            const session = await api("/api/115-cookie/qrcode", {
                method: "POST",
                body: JSON.stringify({app: elements.appSelect.value})
            });
            state.session = session;
            renderSession();
            startTimers();
        } catch (error) {
            setSessionState("failed", "生成失败");
            showError(error.message);
            elements.emptyState.querySelector("p").textContent = "二维码生成失败";
        } finally {
            state.busy = false;
            setControls();
        }
    }

    async function pollSession() {
        if (!state.session?.id) return;
        try {
            const update = await api(`/api/115-cookie/sessions/${encodeURIComponent(state.session.id)}`);
            state.session = {...state.session, ...update};
            renderSession();
            if (terminalStatuses.has(update.status)) stopTimers();
        } catch (error) {
            stopTimers();
            showError(error.message);
        }
    }

    function startTimers() {
        stopTimers();
        state.pollTimer = window.setInterval(pollSession, 2000);
        state.countdownTimer = window.setInterval(renderCountdown, 1000);
        renderCountdown();
    }

    function stopTimers() {
        if (state.pollTimer) window.clearInterval(state.pollTimer);
        if (state.countdownTimer) window.clearInterval(state.countdownTimer);
        state.pollTimer = null;
        state.countdownTimer = null;
    }

    function renderSession() {
        const session = state.session;
        if (!session) return;
        setSessionState(session.status, session.message || "等待扫码");
        elements.startButtonText.textContent = "重新生成";

        if (session.qr_code_png_data_url) {
            elements.qrImage.src = session.qr_code_png_data_url;
            elements.qrImage.classList.remove("hidden");
            elements.emptyState.classList.add("hidden");
        }
        elements.qrStatus.textContent = session.last_error
            ? `${session.message}：${session.last_error}`
            : session.message;
        elements.qrStatus.classList.remove("hidden");

        if (session.cookie_text) {
            state.format = "text";
            renderCookie();
            elements.cookieResult.classList.remove("hidden");
        }
    }

    function renderCountdown() {
        if (!state.session?.created_at || terminalStatuses.has(state.session.status)) {
            elements.countdown.textContent = "";
            return;
        }
        const expiresAt = new Date(state.session.created_at).getTime() + 3 * 60 * 1000;
        const remaining = Math.max(0, Math.ceil((expiresAt - Date.now()) / 1000));
        const minutes = Math.floor(remaining / 60);
        const seconds = String(remaining % 60).padStart(2, "0");
        elements.countdown.textContent = `${minutes}:${seconds}`;
    }

    function setSessionState(status, text) {
        elements.sessionState.dataset.status = status;
        elements.sessionStateText.textContent = text;
    }

    function setServerState(online) {
        elements.serverState.classList.toggle("online", online);
        elements.serverState.classList.toggle("offline", !online);
        elements.serverState.querySelector("span:last-child").textContent = online ? "服务正常" : "服务不可用";
    }

    function setControls() {
        elements.startButton.disabled = state.busy;
        elements.appSelect.disabled = state.busy;
        elements.networkButton.disabled = state.busy || state.networkBusy;
        elements.startButtonText.textContent = state.busy ? "正在生成" : (state.session ? "重新生成" : "生成二维码");
    }

    function selectFormat(format) {
        state.format = format;
        renderCookie();
    }

    function renderCookie() {
        const isText = state.format === "text";
        elements.textTab.classList.toggle("active", isText);
        elements.jsonTab.classList.toggle("active", !isText);
        elements.textTab.setAttribute("aria-selected", String(isText));
        elements.jsonTab.setAttribute("aria-selected", String(!isText));
        elements.cookieOutput.value = isText
            ? (state.session?.cookie_text || "")
            : JSON.stringify(state.session?.cookie_json || [], null, 2);
    }

    async function copyResult() {
        const text = elements.cookieOutput.value;
        if (!text) return;
        try {
            await navigator.clipboard.writeText(text);
        } catch {
            elements.cookieOutput.select();
            document.execCommand("copy");
            elements.cookieOutput.setSelectionRange(0, 0);
        }
        showToast(state.format === "text" ? "文本 CK 已复制" : "JSON Cookie 已复制");
    }

    async function checkNetwork() {
        if (state.networkBusy) return;
        state.networkBusy = true;
        clearError();
        elements.networkResults.classList.add("hidden");
        elements.networkButton.querySelector("span:last-child").textContent = "检测中";
        setControls();
        try {
            const data = await api("/api/115-cookie/network-check", {
                method: "POST",
                body: JSON.stringify({app: elements.appSelect.value, proxy_mode: "direct"})
            });
            renderNetworkResults(data.checks || []);
        } catch (error) {
            showError(error.message);
        } finally {
            state.networkBusy = false;
            elements.networkButton.querySelector("span:last-child").textContent = "检测连接";
            setControls();
        }
    }

    function renderNetworkResults(checks) {
        elements.networkResults.replaceChildren();
        for (const check of checks) {
            const row = document.createElement("div");
            row.className = "network-row";
            const detail = document.createElement("div");
            const name = document.createElement("strong");
            name.textContent = check.name;
            const note = document.createElement("small");
            note.textContent = check.ok ? `${check.host || "115 API"} · ${check.duration_ms} ms` : (check.error || check.advice || "连接失败");
            detail.append(name, note);
            const status = document.createElement("span");
            status.className = check.ok ? "network-ok" : "network-fail";
            status.textContent = check.ok ? "正常" : "失败";
            row.append(detail, status);
            elements.networkResults.append(row);
        }
        elements.networkResults.classList.remove("hidden");
    }

    function showError(message) {
        elements.errorBox.textContent = message;
        elements.errorBox.classList.remove("hidden");
    }

    function clearError() {
        elements.errorBox.textContent = "";
        elements.errorBox.classList.add("hidden");
    }

    let toastTimer;
    function showToast(message) {
        window.clearTimeout(toastTimer);
        elements.toast.textContent = message;
        elements.toast.classList.add("show");
        toastTimer = window.setTimeout(() => elements.toast.classList.remove("show"), 1800);
    }

    elements.startButton.addEventListener("click", startSession);
    elements.networkButton.addEventListener("click", checkNetwork);
    elements.textTab.addEventListener("click", () => selectFormat("text"));
    elements.jsonTab.addEventListener("click", () => selectFormat("json"));
    elements.copyButton.addEventListener("click", copyResult);
    window.addEventListener("beforeunload", stopTimers);
    initialize();
})();
