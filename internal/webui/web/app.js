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
    library: null,
    polling: false,
    shutdownPending: false,
    shutdownObserved: false,
    taskSignature: "",
    savingSettings: false,
    openingBooks: new Set(),
    folderBrowser: { open: false, loading: false, listing: null, request: 0 },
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
      throw new Error(data.error || `操作失败（状态码 ${response.status}）`);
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

  const IMAGE_FILE_EXTS = new Set(["jpg", "jpeg", "png", "gif", "tif", "tiff", "webp"]);

  function libraryGlyphKind(book) {
    if (book.kind === "folder") return "folder";
    const ext = String(book.name || "").toLowerCase().split(".").pop() || "";
    if (ext === "pdf") return "pdf";
    if (IMAGE_FILE_EXTS.has(ext)) return "image";
    return "file";
  }

  function libraryGlyphLabel(kind) {
    return kind === "folder" ? "文件夹" : kind === "pdf" ? "PDF" : kind === "image" ? "图片" : "文件";
  }

  function setLibraryGlyph(parent, kind) {
    let svg;
    if (kind === "pdf") {
      const ns = "http://www.w3.org/2000/svg";
      svg = document.createElementNS(ns, "svg");
      svg.setAttribute("viewBox", "0 0 24 24");
      svg.setAttribute("aria-hidden", "true");
      svg.classList.add("library-glyph");
      for (const d of ["M6 2.7h7.4L18.5 8v13.3H6z", "M13 2.7V8h5.5"]) {
        const path = document.createElementNS(ns, "path");
        path.setAttribute("d", d);
        svg.appendChild(path);
      }
      const label = document.createElementNS(ns, "text");
      label.setAttribute("x", "12.2");
      label.setAttribute("y", "17");
      label.setAttribute("text-anchor", "middle");
      label.textContent = "PDF";
      svg.appendChild(label);
    } else {
      const paths = kind === "folder"
        ? ["M3 7.5A1.5 1.5 0 0 1 4.5 6H9l2 2.2h8.5A1.5 1.5 0 0 1 21 9.7v8.8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5v-11Z"]
        : kind === "image"
          ? ["M4 5h16v14H4z", "m8 15 2.7-3 2.1 2.1 1.5-1.6L18 15", "M8.5 9.5h.01"]
          : ["M6 3h8l4 4v14H6z", "M14 3v4h4"];
      svg = setSvg(parent, "0 0 24 24", paths);
      svg.classList.add("library-glyph");
      return;
    }
    parent.appendChild(svg);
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
          ? ["还没有已结束的任务", "下载完成后，可以在这里回看结果。"]
          : ["还没有下载任务", "把馆藏页面交给上面的输入框。下载进度和结果都会留在这里。"];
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
      const metaParts = [];
      if (shortHost(task.host).toLowerCase() === String(task.displayName || "").toLowerCase()) {
        metaParts.push(["task-host", shortHost(task.host)]);
      }
      metaParts.push(["", task.mode === "iiif" ? "IIIF 原图" : "自动识别"]);
      metaParts.push(["", relativeTime(task.startedAt)]);
      metaParts.forEach(([className, text], index) => {
        if (index) meta.appendChild(el("span", "meta-separator", "·"));
        const item = el("span", className, text);
        if (index === metaParts.length - 1 && task.startedAt) item.title = new Date(task.startedAt).toLocaleString("zh-CN");
        meta.appendChild(item);
      });
      main.appendChild(meta);

      const progress = task.progress || { stage: task.status, percent: task.status === "completed" ? 100 : 0, detail: "" };
      const percent = Math.max(0, Math.min(100, Number(progress.percent) || 0));
      const detail = progress.detail || STATUS_LABEL[task.status] || "";
      const waiting = task.status === "running" && percent === 0;
      const progressBlock = el("div", "task-progress-block");
      const progressRow = el("div", "task-progress-row");
      progressRow.appendChild(el("span", "task-progress-label", detail));
      progressRow.appendChild(el("strong", "task-progress-percent", `${percent}%`));
      const progressBar = el("div", `task-progress${waiting ? " is-waiting" : ""}`);
      progressBar.setAttribute("role", "progressbar");
      progressBar.setAttribute("aria-label", `${task.displayName} 下载进度`);
      progressBar.setAttribute("aria-valuemin", "0");
      progressBar.setAttribute("aria-valuemax", "100");
      progressBar.setAttribute("aria-valuenow", String(percent));
      progressBar.setAttribute("aria-valuetext", `${detail} ${percent}%`);
      const progressFill = el("span", "task-progress-fill");
      progressFill.style.width = `${percent}%`;
      progressBar.appendChild(progressFill);
      progressBlock.appendChild(progressRow);
      progressBlock.appendChild(progressBar);
      main.appendChild(progressBlock);

      if (task.status === "running") {
        const actions = el("div", "task-actions");
        const stop = el("button", "task-action stop");
        stop.type = "button";
        setSvg(stop, "0 0 24 24", ["M8 8h8v8H8z"]);
        stop.appendChild(document.createTextNode("停止"));
        stop.addEventListener("click", () => stopTask(task.id, stop));
        actions.appendChild(stop);
        main.appendChild(actions);
      }
      card.appendChild(main);
      list.appendChild(card);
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

  async function refreshAll() {
    const state = await api("/api/state");
    app.server = state;
    app.tasks = state.tasks || [];
    renderChrome();
    setOffline(false);
    app.taskSignature = JSON.stringify(app.tasks);
    renderTasks();
    if (app.view === "settings") syncSettings();
  }

  async function poll() {
    if (app.polling) return;
    app.polling = true;
    try {
      const state = await api("/api/state");
      const wasRunning = app.server ? app.server.running : 0;
      app.server = state;
      app.tasks = state.tasks || [];
      renderChrome();
      if (app.shutdownPending && app.shutdownObserved) {
        app.shutdownPending = false;
        app.shutdownObserved = false;
        const shutdownButton = $("#shutdownButton");
        if (shutdownButton) {
          shutdownButton.disabled = false;
          shutdownButton.textContent = "退出界面服务";
        }
      }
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
    window.setTimeout(poll, app.server && app.server.running > 0 ? 700 : 1900);
  }

  function setOffline(offline) {
    if (offline && app.shutdownPending) app.shutdownObserved = true;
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
    $("#browseDirectory").disabled = locked;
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
      const glyphKind = libraryGlyphKind(book);
      const card = el("article", "book-card");
      const cover = el("div", `book-cover ${toneFor(book.name)}`);
      cover.appendChild(el("span", "book-type", libraryGlyphLabel(glyphKind)));
      const glyph = el("span", "book-glyph");
      setLibraryGlyph(glyph, glyphKind);
      cover.appendChild(glyph);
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
      const open = el("span", "book-open");
      open.appendChild(document.createTextNode(book.kind === "folder" ? "单击打开文件夹" : "用默认应用打开"));
      setSvg(open, "0 0 24 24", ["M5 12h14m0 0-5-5m5 5-5 5"]);
      card.classList.add("is-openable");
      card.tabIndex = 0;
      card.setAttribute("role", "button");
      card.setAttribute("aria-label", `${book.kind === "folder" ? "打开文件夹" : "打开文件"} ${book.name}`);
      card.addEventListener("click", () => openBook(book.name, card));
      card.addEventListener("keydown", (event) => {
        if (event.target !== card || (event.key !== "Enter" && event.key !== " ")) return;
        event.preventDefault();
        openBook(book.name, card);
      });
      body.appendChild(open);
      card.appendChild(cover);
      card.appendChild(body);
      grid.appendChild(card);
    }
  }

  async function openBook(name, button) {
    if (app.openingBooks.has(name)) return;
    app.openingBooks.add(name);
    const isButton = button instanceof HTMLButtonElement;
    if (button) {
      if (isButton) button.disabled = true;
      button.classList.add("is-opening");
      button.setAttribute("aria-busy", "true");
    }
    try {
      await api("/api/library/open", { method: "POST", body: { name } });
    } catch (error) {
      toast(error.message, "error");
    } finally {
      app.openingBooks.delete(name);
      if (button) {
        if (isButton) button.disabled = false;
        button.classList.remove("is-opening");
        button.removeAttribute("aria-busy");
      }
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

  const FOLDER_ICON = "M3 7.5A1.5 1.5 0 0 1 4.5 6H9l2 2.2h8.5A1.5 1.5 0 0 1 21 9.7v8.8a1.5 1.5 0 0 1-1.5 1.5h-15A1.5 1.5 0 0 1 3 18.5v-11Z";
  const DRIVE_ICONS = ["M4 5h16v11H4z", "M8 20h8M12 16v4"];

  function setFolderError(message) {
    const box = $("#folderError");
    box.hidden = !message;
    box.textContent = message || "";
  }

  function renderFolderDialog() {
    const browser = app.folderBrowser;
    const listing = browser.listing;
    const path = listing ? listing.path : "";
    const loading = browser.loading;
    $("#folderCurrentPath").textContent = path || "此电脑";
    $("#folderUse").disabled = loading || !path;
    $("#folderUp").disabled = loading || !listing || !path;
    $("#folderNew").disabled = loading || !listing || !path;

    const places = $("#folderPlaces");
    places.replaceChildren();
    if (listing) {
      for (const place of listing.places || []) {
        const button = el("button", "folder-place");
        button.type = "button";
        button.classList.toggle("is-active", (place.path || "") === path);
        const icon = el("span", "folder-place-icon");
        setSvg(icon, "0 0 24 24", place.path ? [FOLDER_ICON] : DRIVE_ICONS);
        button.appendChild(icon);
        button.appendChild(el("span", "", place.name));
        button.addEventListener("click", () => loadFolder(place.path));
        places.appendChild(button);
      }
    }

    const crumbs = $("#folderCrumbs");
    crumbs.replaceChildren();
    if (listing) {
      (listing.crumbs || []).forEach((crumb, index, all) => {
        if (index) crumbs.appendChild(el("span", "folder-crumb-sep", "›"));
        const button = el("button", `folder-crumb${index === all.length - 1 ? " is-current" : ""}`, crumb.name);
        button.type = "button";
        if (index === all.length - 1) button.setAttribute("aria-current", "page");
        button.addEventListener("click", () => loadFolder(crumb.path));
        crumbs.appendChild(button);
      });
    }

    const list = $("#folderList");
    list.replaceChildren();
    if (loading) {
      list.appendChild(el("div", "folder-loading", "正在读取文件夹…"));
      return;
    }
    if (!listing) return;
    if (!listing.entries || !listing.entries.length) {
      const empty = el("div", "folder-empty");
      empty.appendChild(el("strong", "", path ? "这里没有子文件夹" : "没有可访问的磁盘"));
      empty.appendChild(el("span", "", path ? "可以直接选择当前文件夹" : "请确认磁盘已经连接"));
      list.appendChild(empty);
      return;
    }
    for (const entry of listing.entries) {
      const button = el("button", "folder-entry");
      button.type = "button";
      const icon = el("span", "folder-entry-icon");
      setSvg(icon, "0 0 24 24", path ? [FOLDER_ICON] : DRIVE_ICONS);
      button.appendChild(icon);
      button.appendChild(el("span", "folder-entry-name", entry.name));
      button.appendChild(el("span", "folder-entry-arrow", "›"));
      button.addEventListener("click", () => loadFolder(entry.path));
      list.appendChild(button);
    }
  }

  async function loadFolder(path, fallbackPath) {
    const browser = app.folderBrowser;
    const ticket = browser.request + 1;
    browser.request = ticket;
    browser.loading = true;
    setFolderError("");
    renderFolderDialog();
    try {
      const listing = await api(`/api/folders?path=${encodeURIComponent(path || "")}`);
      if (!browser.open || ticket !== browser.request) return;
      browser.listing = listing;
      browser.loading = false;
      $("#folderNewRow").hidden = true;
      $("#folderNewName").value = "";
      renderFolderDialog();
    } catch (error) {
      if (!browser.open || ticket !== browser.request) return;
      browser.loading = false;
      if (fallbackPath !== undefined && path && fallbackPath && path.toLowerCase() !== fallbackPath.toLowerCase()) {
        return loadFolder(fallbackPath);
      }
      setFolderError(error.message || "无法读取文件夹");
      renderFolderDialog();
    }
  }

  function openFolderDialog() {
    if (!app.server || app.server.envOverride) return;
    const browser = app.folderBrowser;
    browser.open = true;
    browser.listing = null;
    browser.loading = false;
    browser.request += 1;
    $("#folderModal").hidden = false;
    $("#folderNewRow").hidden = true;
    $("#folderNewName").value = "";
    setFolderError("");
    renderFolderDialog();
    const start = ($("#settingsDir").value || "").trim() || app.server.downloadDir || "";
    loadFolder(start, app.server.downloadDir || "");
    window.setTimeout(() => $("#folderClose").focus(), 30);
  }

  function closeFolderDialog(focusBrowse = true) {
    const browser = app.folderBrowser;
    if (!browser.open) return;
    browser.open = false;
    browser.request += 1;
    browser.loading = false;
    $("#folderModal").hidden = true;
    $("#folderNewRow").hidden = true;
    if (focusBrowse) window.setTimeout(() => $("#browseDirectory").focus(), 0);
  }

  function chooseFolder() {
    const browser = app.folderBrowser;
    if (!browser.listing || !browser.listing.path || browser.loading) return;
    $("#settingsDir").value = browser.listing.path;
    closeFolderDialog(false);
    toast("已选择下载目录，记得点击“保存设置”");
    $("#settingsDir").focus();
  }

  function openNewFolderRow() {
    const browser = app.folderBrowser;
    if (!browser.listing || !browser.listing.path || browser.loading) return;
    setFolderError("");
    $("#folderNewRow").hidden = false;
    $("#folderNewName").value = "";
    $("#folderNewName").focus();
  }

  function closeNewFolderRow() {
    $("#folderNewRow").hidden = true;
    $("#folderNewName").value = "";
  }

  async function createFolderFromDialog() {
    const browser = app.folderBrowser;
    const listing = browser.listing;
    if (!listing || !listing.path) return;
    const name = $("#folderNewName").value.trim();
    if (!name) {
      setFolderError("请输入新文件夹名称");
      $("#folderNewName").focus();
      return;
    }
    const button = $("#folderCreate");
    button.disabled = true;
    try {
      const created = await api("/api/folders/create", { method: "POST", body: { parent: listing.path, name } });
      closeNewFolderRow();
      await loadFolder(created.path);
    } catch (error) {
      setFolderError(error.message || "新建文件夹失败");
    } finally {
      button.disabled = false;
    }
  }

  async function shutdownService() {
    if (!window.confirm("退出界面服务？正在运行的下载任务会停止，已下载的文件会保留。")) return;
    try {
      await api("/api/shutdown", { method: "POST" });
      app.shutdownPending = true;
      app.shutdownObserved = false;
      toast("界面服务已退出；再次点击 Bookget 图标后，这个页面会自动恢复");
      $("#shutdownButton").disabled = true;
      $("#shutdownButton").textContent = "界面服务已退出";
    } catch (error) {
      toast(error.message, "error");
    }
  }

  function clearFinished() {
    api("/api/tasks/clear", { method: "POST" }).then((result) => {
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
    $("#browseDirectory").addEventListener("click", openFolderDialog);
    $("#folderClose").addEventListener("click", closeFolderDialog);
    $("#folderCancel").addEventListener("click", closeFolderDialog);
    $("#folderUse").addEventListener("click", chooseFolder);
    $("#folderUp").addEventListener("click", () => {
      const listing = app.folderBrowser.listing;
      if (listing && listing.path) loadFolder(listing.parent);
    });
    $("#folderModal").addEventListener("click", (event) => {
      if (event.target === event.currentTarget) closeFolderDialog();
    });
    $("#folderNew").addEventListener("click", openNewFolderRow);
    $("#folderNewName").addEventListener("keydown", (event) => {
      if (event.key === "Enter") { event.preventDefault(); createFolderFromDialog(); }
      if (event.key === "Escape") { event.preventDefault(); closeNewFolderRow(); }
    });
    $("#folderCreate").addEventListener("click", createFolderFromDialog);
    $("#folderCreateCancel").addEventListener("click", closeNewFolderRow);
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
      if (app.folderBrowser.open) {
        if (event.key === "Escape") {
          event.preventDefault();
          closeFolderDialog();
        }
        return;
      }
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
