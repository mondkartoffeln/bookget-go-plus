(() => {
  "use strict";

  const $ = (selector, root = document) => root.querySelector(selector);
  const $$ = (selector, root = document) => Array.from(root.querySelectorAll(selector));

  const app = {
    view: "download",
    mode: "auto",
    filter: "all",
    server: null,
    tasks: [],
    openLogs: new Set(),
    details: new Map(),
    library: null,
    polling: false,
    shutdown: false,
    taskSignature: "",
    savingSettings: false,
    pickingDirectory: false,
  };

  const STATUS_COPY = {
    running: "正在连接馆藏并下载原图，可以在下方查看日志。",
    completed: "下载引擎已结束处理，文件保存在当前书库。",
    failed: "下载引擎异常退出，展开日志可以查看具体原因。",
    stopped: "已按你的要求停止，下次可以继续未完成的部分。",
  };

  const STATUS_LABEL = {
    running: "下载中",
    completed: "已完成",
    failed: "失败",
    stopped: "已停止",
  };

  function el(tag, className, text) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  }

  function setSvg(parent, viewBox, paths) {
    const ns = "http://www.w3.org/2000/svg";
    const svg = document.createElementNS(ns, "svg");
    svg.setAttribute("viewBox", viewBox);
    svg.setAttribute("aria-hidden", "true");
    for (const d of paths) {
      const path = document.createElementNS(ns, "path");
      path.setAttribute("d", d);
      svg.appendChild(path);
    }
    parent.appendChild(svg);
    return svg;
  }

  async function api(path, options = {}) {
    const opts = { ...options, headers: { ...(options.headers || {}) } };
    if (opts.body && typeof opts.body !== "string") {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(opts.body);
    }
    let response;
    try {
      response = await fetch(path, opts);
    } catch (cause) {
      throw new Error("界面服务暂时不可达，请确认 bookget-ui 仍在运行");
    }
    let data = {};
    try { data = await response.json(); } catch (_) { /* non-JSON errors are handled below */ }
    if (!response.ok) {
      throw new Error(data.error || `操作失败（HTTP ${response.status}）`);
    }
    return data;
  }

  function toast(message, kind = "ok") {
    const region = $("#toastRegion");
    const item = el("div", `toast${kind === "error" ? " is-error" : ""}`, message);
    region.appendChild(item);
    window.setTimeout(() => item.remove(), 3800);
  }

  function basename(path) {
    if (!path) return "我的书库";
    const parts = String(path).split(/[\\/]+/).filter(Boolean);
    return parts.length ? parts[parts.length - 1] : path;
  }

  function formatBytes(bytes) {
    const n = Number(bytes) || 0;
    if (n < 1024) return `${n} B`;
    const units = ["KB", "MB", "GB", "TB"];
    let value = n;
    let index = -1;
    do { value /= 1024; index += 1; } while (value >= 1024 && index < units.length - 1);
    return `${value >= 100 ? value.toFixed(0) : value.toFixed(1)} ${units[index]}`;
  }

  function relativeTime(value) {
    if (!value) return "";
    const then = new Date(value).getTime();
    if (!Number.isFinite(then)) return "";
    const seconds = Math.max(0, Math.round((Date.now() - then) / 1000));
    if (seconds < 45) return "刚刚";
    if (seconds < 3600) return `${Math.max(1, Math.round(seconds / 60))} 分钟前`;
    if (seconds < 86400) return `${Math.max(1, Math.round(seconds / 3600))} 小时前`;
    return new Date(value).toLocaleDateString("zh-CN", { month: "numeric", day: "numeric" });
  }

  function shortHost(host) {
    return String(host || "").replace(/^www\./, "");
  }

  function toneFor(text) {
    let hash = 0;
    for (const char of String(text || "")) hash = (hash * 31 + char.codePointAt(0)) % 9973;
    return `tone-${hash % 6}`;
  }

  function firstGlyph(text) {
    const trimmed = String(text || "书").trim();
    return Array.from(trimmed)[0]?.toUpperCase() || "书";
  }

  function renderChrome() {
    const server = app.server;
    if (!server) return;
    const dirName = basename(server.downloadDir);
    $("#sidebarDirName").textContent = dirName === "." || dirName === "/" ? "我的书库" : dirName;
    $("#sidebarDirPath").textContent = server.downloadDir;
    $("#sidebarDirPath").title = server.downloadDir;
    $("#engineDot").classList.toggle("is-offline", !server.cliReady);
    $("#settingsEngineDot").classList.toggle("is-offline", !server.cliReady);
    $("#engineLabel").textContent = server.cliReady ? "本地引擎已就绪" : "未找到下载引擎";
    $("#settingsEngineLabel").textContent = server.cliReady ? "引擎在线，可以开始下载" : "找不到 bookget 下载引擎";
    $("#settingsCliPath").textContent = server.cliPath || "未找到同目录的 bookget.exe";
    $("#versionLabel").textContent = `bookget GO+ · 界面 ${server.version}`;
    const counts = server.counts || {};
    const taskCount = counts.total || 0;
    $("#navTaskCount").hidden = taskCount === 0;
    $("#navTaskCount").textContent = String(taskCount);
    $("#taskSectionCount").textContent = String(taskCount);
    $("#clearFinishedButton").hidden = taskCount - (counts.running || 0) === 0;
    if (server.envOverride) {
      $("#settingsHint").textContent = "环境变量 BOOKGET_DIR 正在覆盖界面设置。取消该变量后，才能在界面修改保存位置。";
    } else {
      $("#settingsHint").textContent = "支持中文、空格和较深的目录；绝对路径可以直接粘贴。";
    }
  }

  function makeEmpty(iconPaths, title, text) {
    const box = el("div", "empty-state");
    const icon = el("div", "empty-icon");
    setSvg(icon, "0 0 24 24", iconPaths);
    box.appendChild(icon);
    box.appendChild(el("strong", "", title));
    box.appendChild(el("p", "", text));
    return box;
  }

  function renderTasks() {
    const list = $("#taskList");
    const scrolls = new Map();
    $$(".log-panel", list).forEach((panel) => {
      const card = panel.closest(".task-card");
      if (card) scrolls.set(card.dataset.id, panel.scrollTop);
    });
    const filtered = app.tasks.filter((task) => {
      if (app.filter === "active") return task.status === "running";
      if (app.filter === "done") return task.status !== "running";
      return true;
    });
    list.replaceChildren();
    if (!filtered.length) {
      const copy = app.filter === "active"
        ? ["现在没有进行中的下载", "新的任务会出现在这里。也可以在上面粘贴一个地址开始。"]
        : app.filter === "done"
          ? ["还没有已结束的任务", "下载完成后，可以在这里回看结果和日志。"]
          : ["还没有下载任务", "把馆藏页面交给上面的输入框。下载进度、结果和日志都会留在这里。"];
      const empty = makeEmpty(
        ["M12 3v12", "m7.5 10.5 4.5 4.5 4.5-4.5", "M4 20h16"],
        copy[0], copy[1]
      );
      empty.classList.add("task-empty");
      list.appendChild(empty);
      return;
    }

    for (const task of filtered) {
      const card = el("article", `task-card is-${task.status}`);
      card.dataset.id = task.id;
      const avatar = el("div", `task-avatar ${toneFor(task.id)}`, firstGlyph(task.displayName));
      card.appendChild(avatar);
      const main = el("div", "task-main");
      const top = el("div", "task-top");
      top.appendChild(el("h3", "task-name", task.displayName));
      const pill = el("span", `status-pill status-${task.status}`);
      pill.appendChild(el("span", "status-dot"));
      pill.appendChild(document.createTextNode(STATUS_LABEL[task.status] || task.status));
      top.appendChild(pill);
      main.appendChild(top);

      const meta = el("div", "task-meta");
      meta.appendChild(el("span", "task-host", shortHost(task.host)));
      for (const text of ["·", task.mode === "iiif" ? "IIIF 原图" : "自动识别", "·"]) {
        const sep = el("span", text === "·" ? "meta-separator" : "", text === "·" ? "·" : text);
        meta.appendChild(sep);
      }
      const when = el("span", "", relativeTime(task.startedAt));
      if (task.startedAt) when.title = new Date(task.startedAt).toLocaleString("zh-CN");
      meta.appendChild(when);
      main.appendChild(meta);

      main.appendChild(el("p", "task-copy", STATUS_COPY[task.status] || ""));
      if (task.status === "running") {
        const progress = el("div", "task-progress");
        progress.setAttribute("role", "progressbar");
        progress.setAttribute("aria-label", "正在下载");
        progress.appendChild(el("span"));
        main.appendChild(progress);
      }

      const actions = el("div", "task-actions");
      if (task.status === "running") {
        const stop = el("button", "task-action stop");
        stop.type = "button";
        setSvg(stop, "0 0 24 24", ["M8 8h8v8H8z"]);
        stop.appendChild(document.createTextNode("停止"));
        stop.addEventListener("click", () => stopTask(task.id, stop));
        actions.appendChild(stop);
      }
      const logButton = el("button", "task-action log-toggle");
      logButton.type = "button";
      logButton.setAttribute("aria-expanded", app.openLogs.has(task.id) ? "true" : "false");
      setSvg(logButton, "0 0 24 24", ["M5 6h14M5 11h14M5 16h8"]);
      const count = task.logLineCount ? ` · ${task.logLineCount}` : "";
      logButton.appendChild(document.createTextNode(`查看日志${count}`));
      logButton.addEventListener("click", () => toggleLogs(task.id));
      actions.appendChild(logButton);
      main.appendChild(actions);

      if (app.openLogs.has(task.id)) {
        const panel = el("div", "log-panel");
        panel.tabIndex = 0;
        panel.setAttribute("aria-label", "任务日志");
        const pre = el("pre");
        const detail = app.details.get(task.id);
        if (detail && detail.logs && detail.logs.length) {
          pre.textContent = detail.logs.join("\n");
        } else {
          pre.textContent = detail ? "下载引擎暂时没有输出日志。" : "正在读取日志…";
          pre.classList.add("log-empty");
        }
        panel.appendChild(pre);
        main.appendChild(panel);
      }
      card.appendChild(main);
      list.appendChild(card);
      if (app.openLogs.has(task.id)) {
        const panel = $(".log-panel", card);
        if (panel) panel.scrollTop = scrolls.get(task.id) || 0;
      }
    }
  }

  async function stopTask(id, button) {
    button.disabled = true;
    try {
      await api(`/api/tasks/${encodeURIComponent(id)}/stop`, { method: "POST" });
      toast("已发送停止请求");
      await refreshAll();
    } catch (error) {
      toast(error.message, "error");
      button.disabled = false;
    }
  }

  async function toggleLogs(id) {
    if (app.openLogs.has(id)) {
      app.openLogs.delete(id);
      renderTasks();
      return;
    }
    app.openLogs.add(id);
    renderTasks();
    await refreshDetail(id);
    renderTasks();
  }

  async function refreshDetail(id) {
    try {
      const detail = await api(`/api/tasks/${encodeURIComponent(id)}`);
      app.details.set(id, detail);
    } catch (error) {
      if (error.message.includes("找不到")) {
        app.openLogs.delete(id);
        app.details.delete(id);
      }
    }
  }

  async function refreshAll() {
    const state = await api("/api/state");
    app.server = state;
    app.tasks = state.tasks || [];
    renderChrome();
    setOffline(false);
    await Promise.all(Array.from(app.openLogs).map((id) => refreshDetail(id)));
    app.taskSignature = JSON.stringify(app.tasks);
    renderTasks();
    if (app.view === "settings") syncSettings();
  }

  async function poll() {
    if (app.polling || app.shutdown) return;
    app.polling = true;
    try {
      const state = await api("/api/state");
      const wasRunning = app.server ? app.server.running : 0;
      app.server = state;
      app.tasks = state.tasks || [];
      renderChrome();
      await Promise.all(Array.from(app.openLogs).map((id) => refreshDetail(id)));
      const signature = JSON.stringify(app.tasks);
      if (signature !== app.taskSignature) {
        app.taskSignature = signature;
        renderTasks();
      }
      if (wasRunning > 0 && state.running === 0) {
        loadLibrary().catch(() => {});
      }
      if (app.view === "settings") syncSettings();
      setOffline(false);
    } catch (error) {
      setOffline(true);
    } finally {
      app.polling = false;
    }
    if (!app.shutdown) window.setTimeout(poll, app.server && app.server.running > 0 ? 700 : 1900);
  }

  function setOffline(offline) {
    $("#offlineBanner").hidden = !offline;
    $("#engineDot").classList.toggle("is-offline", offline);
    $("#settingsEngineDot").classList.toggle("is-offline", offline);
    if (offline) {
      $("#engineLabel").textContent = "界面服务暂时离线";
      $("#settingsEngineLabel").textContent = "界面服务暂时离线，页面会自动重连";
    }
  }

  function applyFilter(filter) {
    app.filter = filter;
    $$(".filter-switch button").forEach((item) => item.classList.toggle("is-active", item.dataset.filter === filter));
    renderTasks();
  }

  function switchView(view) {
    app.view = view;
    document.body.classList.remove("menu-open");
    $$(".nav-item").forEach((item) => item.classList.toggle("is-active", item.dataset.view === view));
    $$(".view").forEach((section) => section.classList.toggle("is-active", section.id === `view-${view}`));
    const titles = { download: "新下载", library: "书库", settings: "设置" };
    $("#topbarTitle").textContent = titles[view];
    $("#contentScroll").scrollTop = 0;
    if (view === "library") loadLibrary().catch(showToastError);
    if (view === "settings") syncSettings();
    if (view === "download") window.setTimeout(() => $("#urlInput").focus(), 60);
  }

  function showToastError(error) { toast(error.message || String(error), "error"); }

  function syncSettings() {
    if (!app.server) return;
    const input = $("#settingsDir");
    if (document.activeElement !== input) input.value = app.server.downloadDir;
    const locked = Boolean(app.server.envOverride);
    input.disabled = locked;
    $("#browseDirectory").disabled = locked || app.pickingDirectory;
    $("#saveSettings").disabled = locked || app.savingSettings;
    if (app.server.configError) {
      const message = $("#settingsMessage");
      message.hidden = false;
      message.classList.add("is-error");
      message.textContent = app.server.configError;
    }
  }

  async function loadLibrary() {
    const data = await api("/api/library");
    app.library = data;
    renderLibrary();
    $("#navLibraryCount").hidden = !data.total;
    $("#navLibraryCount").textContent = String(data.total);
  }

  function renderLibrary() {
    const data = app.library;
    if (!data) return;
    $("#libraryStatCount").textContent = String(data.total);
    $("#libraryStatSize").textContent = formatBytes(data.totalSize);
    $("#libraryRoot").textContent = data.root;
    $("#libraryRoot").title = data.root;
    const subtitle = data.total
      ? `${data.total} 项内容，最近更新的排在前面${data.total > data.shown ? `，这里显示前 ${data.shown} 项` : ""}。`
      : "已经下载的书籍和文件会出现在这里。";
    $("#librarySubtitle").textContent = subtitle;
    const grid = $("#bookGrid");
    grid.replaceChildren();
    if (!data.books || !data.books.length) {
      const empty = makeEmpty(
        ["M4 6.5A2.5 2.5 0 0 1 6.5 4H20v15H6.5A2.5 2.5 0 0 0 4 21.5v-15Z", "M4 19.5A2.5 2.5 0 0 1 6.5 17H20"],
        "书库还是空的",
        "完成一次下载后，原图和书籍会按文件夹出现在这里。也可以点击右上角打开下载目录。"
      );
      empty.classList.add("library-empty");
      grid.appendChild(empty);
      return;
    }
    for (const book of data.books) {
      const card = el("article", "book-card");
      const cover = el("div", `book-cover ${toneFor(book.name)}`);
      cover.appendChild(el("span", "book-type", book.kind === "folder" ? "文件夹" : "文件"));
      cover.appendChild(el("span", "book-glyph", firstGlyph(book.name)));
      const body = el("div", "book-body");
      const name = el("h3", "book-name", book.name);
      name.title = book.name;
      body.appendChild(name);
      const meta = el("div", "book-meta");
      meta.appendChild(el("span", "", book.kind === "folder" ? `${book.files} 个文件` : "单独文件"));
      meta.appendChild(el("span", "", "·"));
      meta.appendChild(el("span", "", formatBytes(book.size)));
      meta.appendChild(el("span", "", "·"));
      meta.appendChild(el("span", "", relativeTime(book.modTime)));
      body.appendChild(meta);
      const open = el("button", "book-open");
      open.type = "button";
      open.appendChild(document.createTextNode(book.kind === "folder" ? "在文件夹中打开" : "在目录中显示"));
      setSvg(open, "0 0 24 24", ["M5 12h14m0 0-5-5m5 5-5 5"]);
      open.addEventListener("click", () => openBook(book.name, open));
      body.appendChild(open);
      card.appendChild(cover);
      card.appendChild(body);
      grid.appendChild(card);
    }
  }

  async function openBook(name, button) {
    if (button) button.disabled = true;
    try {
      await api("/api/library/open", { method: "POST", body: { name } });
      if (button) button.disabled = false;
    } catch (error) {
      toast(error.message, "error");
      if (button) button.disabled = false;
    }
  }

  async function openDownloadDirectory() {
    const button = $("#openDownloadFolder");
    button.disabled = true;
    try {
      await api("/api/library/open", { method: "POST", body: {} });
      toast("已在文件管理器中打开下载目录");
    } catch (error) {
      toast(error.message, "error");
    } finally {
      button.disabled = false;
    }
  }

  async function submitDownload(event) {
    event.preventDefault();
    if (event.isComposing) return;
    const input = $("#urlInput");
    const errorBox = $("#formError");
    const button = $("#startButton");
    const rawURL = input.value.trim();
    errorBox.hidden = true;
    $("#downloadForm").classList.remove("has-error");
    if (!rawURL) {
      showFormError("先粘贴一个馆藏页面或 IIIF 清单地址。");
      input.focus();
      return;
    }
    if (!/^https?:\/\//i.test(rawURL) || /\s/.test(rawURL)) {
      showFormError("这不像一个完整网址，请确认它以 http:// 或 https:// 开头，而且中间没有空格或换行。");
      input.focus();
      return;
    }
    button.disabled = true;
    const label = $("span", button);
    if (label) label.textContent = "正在提交…";
    try {
      const result = await api("/api/download", {
        method: "POST",
        body: { url: rawURL, name: $("#nameInput").value.trim(), mode: app.mode },
      });
      input.value = "";
      $("#nameInput").value = "";
      app.tasks.unshift(result.task);
      app.filter = "all";
      $$(".filter-switch button").forEach((item) => item.classList.toggle("is-active", item.dataset.filter === "all"));
      renderTasks();
      toast("任务已开始，正在读取馆藏信息");
      await refreshAll();
      input.focus();
    } catch (error) {
      showFormError(error.message);
    } finally {
      button.disabled = false;
      if (label) label.textContent = "开始下载";
    }
  }

  function showFormError(message) {
    const errorBox = $("#formError");
    errorBox.textContent = message;
    errorBox.hidden = false;
    $("#downloadForm").classList.add("has-error");
  }

  function setMode(mode) {
    app.mode = mode;
    $$(".mode-button").forEach((button) => {
      const active = button.dataset.mode === mode;
      button.classList.toggle("is-active", active);
      button.setAttribute("aria-pressed", active ? "true" : "false");
    });
    $("#modeHint").textContent = mode === "iiif"
      ? "直接读取 IIIF 清单，并用 --downloader_mode 2 --dzi=false 下载原图，不做逐块拼图。"
      : "自动识别会读取站点适配器；也可以直接给 IIIF 清单，让 bookget 从原图服务下载。";
  }

  async function saveSettings() {
    if (app.savingSettings) return;
    app.savingSettings = true;
    const button = $("#saveSettings");
    button.disabled = true;
    const message = $("#settingsMessage");
    message.hidden = true;
    message.classList.remove("is-error");
    try {
      const state = await api("/api/settings", { method: "POST", body: { downloadDir: $("#settingsDir").value } });
      app.server = state;
      app.server.configError = "";
      app.tasks = state.tasks || [];
      renderChrome();
      $("#settingsDir").value = state.downloadDir;
      message.hidden = false;
      message.textContent = "下载目录已保存。之后的新任务会使用这个位置。";
      toast("下载目录已更新");
      await loadLibrary();
    } catch (error) {
      message.hidden = false;
      message.classList.add("is-error");
      message.textContent = error.message;
      toast(error.message, "error");
    } finally {
      app.savingSettings = false;
      button.disabled = false;
    }
  }

  async function browseDirectory() {
    if (app.pickingDirectory) return;
    app.pickingDirectory = true;
    const button = $("#browseDirectory");
    button.disabled = true;
    try {
      const result = await api("/api/pick-directory", { method: "POST" });
      if (result.path) {
        $("#settingsDir").value = result.path;
        $("#settingsDir").focus();
      }
    } catch (error) {
      toast(error.message, "error");
    } finally {
      app.pickingDirectory = false;
      button.disabled = false;
    }
  }

  async function shutdownService() {
    if (!window.confirm("退出界面服务？正在运行的下载任务会停止，已下载的文件会保留。")) return;
    try {
      await api("/api/shutdown", { method: "POST" });
      app.shutdown = true;
      toast("界面服务已退出，可以关闭这个标签页");
      $("#shutdownButton").disabled = true;
      $("#shutdownButton").textContent = "界面服务已退出";
      window.setTimeout(() => window.close(), 250);
    } catch (error) {
      toast(error.message, "error");
    }
  }

  function clearFinished() {
    api("/api/tasks/clear", { method: "POST" }).then((result) => {
      app.openLogs.clear();
      app.details.clear();
      toast(result.removed ? `已清除 ${result.removed} 条任务记录，下载的文件不受影响` : "没有可清除的任务");
      refreshAll().catch(showToastError);
    }).catch(showToastError);
  }

  function bindEvents() {
    $$(".nav-item").forEach((button) => button.addEventListener("click", () => switchView(button.dataset.view)));
    $("#newTaskButton").addEventListener("click", () => switchView("download"));
    $("#quickSettings").addEventListener("click", () => switchView("settings"));
    $("#quickSettings").addEventListener("click", (event) => event.stopPropagation());
    $("#sidebarLibraryCard").addEventListener("click", () => switchView("library"));
    $("#mobileMenu").addEventListener("click", () => document.body.classList.toggle("menu-open"));
    $("#sidebarScrim").addEventListener("click", () => document.body.classList.remove("menu-open"));
    $("#downloadForm").addEventListener("submit", submitDownload);
    $("#urlInput").addEventListener("keydown", (event) => {
      if (event.key === "Enter" && !event.shiftKey && !event.isComposing) {
        event.preventDefault();
        $("#downloadForm").requestSubmit();
      }
    });
    $("#urlInput").addEventListener("input", () => {
      $("#formError").hidden = true;
      $("#downloadForm").classList.remove("has-error");
    });
    $$(".mode-button").forEach((button) => button.addEventListener("click", () => setMode(button.dataset.mode)));
    $$(".filter-switch button").forEach((button) => button.addEventListener("click", () => applyFilter(button.dataset.filter)));
    $("#clearFinishedButton").addEventListener("click", clearFinished);
    $("#openDownloadFolder").addEventListener("click", openDownloadDirectory);
    $("#saveSettings").addEventListener("click", saveSettings);
    $("#browseDirectory").addEventListener("click", browseDirectory);
    $("#settingsDir").addEventListener("keydown", (event) => {
      if (event.key === "Enter") { event.preventDefault(); saveSettings(); }
    });
    $("#shutdownButton").addEventListener("click", shutdownService);
    $("#retryConnection").addEventListener("click", async () => {
      const button = $("#retryConnection");
      button.disabled = true;
      try {
        await refreshAll();
        setOffline(false);
      } catch (error) {
        setOffline(true);
      } finally {
        button.disabled = false;
      }
    });
    document.addEventListener("keydown", (event) => {
      const tag = (event.target.tagName || "").toLowerCase();
      if (event.key.toLowerCase() === "n" && !event.ctrlKey && !event.metaKey && !event.altKey && !["input", "textarea", "select"].includes(tag)) {
        event.preventDefault();
        switchView("download");
      }
      if (event.key === "Escape") {
        document.body.classList.remove("menu-open");
      }
    });
  }

  async function init() {
    bindEvents();
    try {
      const state = await api("/api/state");
      app.server = state;
      app.tasks = state.tasks || [];
      app.taskSignature = JSON.stringify(app.tasks);
      renderChrome();
      renderTasks();
      loadLibrary().catch(() => {});
      syncSettings();
      window.setTimeout(poll, 1800);
      window.setTimeout(() => $("#urlInput").focus(), 120);
    } catch (error) {
      setOffline(true);
      renderTasks();
      window.setTimeout(poll, 1200);
    }
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init);
  } else {
    init();
  }
})();
