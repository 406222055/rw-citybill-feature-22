const api = {
  login: "/api/auth/login",
  logout: "/api/auth/logout",
  me: "/api/auth/me",
  permissions: "/api/auth/permissions",
  overview: "/api/overview",
  orders: "/api/orders",
  settlements: "/api/settlements",
  exportSettlements: "/api/settlements/export",
  auditLogs: "/api/audit-logs",
  pricing: "/api/pricing",
  users: "/api/users",
};

const stateText = {
  draft: "待结算",
  settled: "待收款",
  paid: "已收款",
  cancelled: "已取消",
  refunded: "已退款",
};

const vehicleText = {
  bike: "电动车",
  van: "面包车",
  truck: "厢货",
};

const roleText = {
  dispatcher: "调度员",
  finance: "财务",
  admin: "管理员",
};

let currentUser = null;
let userPermissions = [];

const money = (cent) => `¥${(cent / 100).toFixed(2)}`;

function fmtTime(value) {
  if (!value) return "-";
  return new Date(value).toLocaleString("zh-CN", { hour12: false });
}

function escapeHtml(value) {
  return String(value ?? "")
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&#039;");
}

function hasPerm(perm) {
  return userPermissions.includes(perm);
}

async function request(url, options = {}) {
  const headers = { "Content-Type": "application/json" };
  if (currentUser?.token) {
    headers["Authorization"] = `Bearer ${currentUser.token}`;
  }
  const res = await fetch(url, {
    headers,
    credentials: "include",
    ...options,
  });
  if (res.status === 401) {
    handleUnauthorized();
    throw new Error("未登录或会话已过期");
  }
  if (res.status === 403) {
    const data = await res.json().catch(() => ({}));
    const isWriteOp = options.method && options.method !== "GET";
    if (isWriteOp) {
      alert(data.error || "权限不足，无法执行此操作");
    }
    const err = new Error(data.error || "权限不足");
    err.silent = !isWriteOp;
    throw err;
  }
  const contentType = res.headers.get("content-type");
  if (contentType && contentType.includes("text/csv")) {
    return res.blob();
  }
  const data = await res.json();
  if (!res.ok) {
    throw new Error(data.error || "请求失败");
  }
  return data;
}

function handleUnauthorized() {
  currentUser = null;
  userPermissions = [];
  sessionStorage.removeItem("currentUser");
  showLoginPage();
}

function showLoginPage() {
  document.getElementById("loginPage").classList.remove("hidden");
  document.getElementById("appPage").classList.add("hidden");
  document.getElementById("loginForm").reset();
}

function showAppPage() {
  document.getElementById("loginPage").classList.add("hidden");
  document.getElementById("appPage").classList.remove("hidden");
  document.getElementById("userName").textContent = currentUser.name;
  document.getElementById("userRole").textContent = roleText[currentUser.role] || currentUser.role;
  applyPermissionUI();
  initView();
}

function applyPermissionUI() {
  document.querySelectorAll("[data-perm]").forEach((el) => {
    const perm = el.getAttribute("data-perm");
    if (!hasPerm(perm)) {
      el.classList.add("hidden");
    } else {
      el.classList.remove("hidden");
    }
  });

  const navLinks = document.querySelectorAll(".nav-link");
  let firstVisible = null;
  navLinks.forEach((link) => {
    if (!link.classList.contains("hidden") && !firstVisible) {
      firstVisible = link.getAttribute("href").substring(1);
    }
  });

  if (!window.location.hash || window.location.hash === "#") {
    if (firstVisible) {
      window.location.hash = firstVisible;
    }
  } else {
    const hashPerm = document.querySelector(`a[href="${window.location.hash}"]`)?.getAttribute("data-perm");
    if (hashPerm && !hasPerm(hashPerm)) {
      if (firstVisible) {
        window.location.hash = firstVisible;
      }
    }
  }
}

function initView() {
  const hash = window.location.hash.substring(1) || "orders";
  showView(hash);
}

function showView(viewName) {
  document.querySelectorAll(".view-section").forEach((sec) => {
    sec.classList.add("hidden");
  });
  const view = document.getElementById(`${viewName}View`);
  if (view) {
    view.classList.remove("hidden");
  }

  document.querySelectorAll(".nav-link").forEach((link) => {
    link.style.background = "";
    if (link.getAttribute("href") === `#${viewName}`) {
      link.style.background = "rgba(255, 255, 255, 0.15)";
    }
  });

  if (viewName === "orders") {
    if (hasPerm("settlement:view") || hasPerm("audit:view")) {
      loadAll();
    } else {
      loadOrdersOnly();
    }
  } else if (viewName === "settlements") {
    loadAll();
  } else if (viewName === "audit") {
    loadAuditLogs();
  } else if (viewName === "pricing") {
    loadPricing();
  } else if (viewName === "users") {
    loadUsers();
  }
}

async function loadOrdersOnly() {
  const promises = [];
  let overviewData, ordersData;

  promises.push(
    request(api.overview)
      .then((d) => { overviewData = d; })
      .catch((e) => { if (!e.silent) console.error(e); }),
    request(api.orders)
      .then((d) => { ordersData = d; })
      .catch((e) => { if (!e.silent) console.error(e); })
  );

  await Promise.all(promises);

  if (overviewData) renderStats(overviewData);
  if (ordersData) renderOrders(ordersData);
}

async function loadAll() {
  const promises = [];
  let overviewData, ordersData, settlementsData, logsData;

  if (hasPerm("order:view")) {
    promises.push(
      request(api.overview)
        .then((d) => { overviewData = d; })
        .catch((e) => { if (!e.silent) console.error(e); }),
      request(api.orders)
        .then((d) => { ordersData = d; })
        .catch((e) => { if (!e.silent) console.error(e); })
    );
  }

  if (hasPerm("settlement:view")) {
    promises.push(
      request(api.settlements)
        .then((d) => { settlementsData = d; })
        .catch((e) => { if (!e.silent) console.error(e); })
    );
  }

  if (hasPerm("audit:view")) {
    promises.push(
      request(api.auditLogs)
        .then((d) => { logsData = d; })
        .catch((e) => { if (!e.silent) console.error(e); })
    );
  }

  await Promise.all(promises);

  if (overviewData) renderStats(overviewData);
  if (ordersData) renderOrders(ordersData);
  if (settlementsData) renderSettlements(settlementsData);
  if (logsData) renderAuditLogs(logsData);
}

async function loadAuditLogs() {
  try {
    const logs = await request(api.auditLogs);
    renderAuditFullLogs(logs);
  } catch (err) {
    console.error(err);
  }
}

async function loadPricing() {
  try {
    const pricing = await request(api.pricing);
    renderPricing(pricing);
  } catch (err) {
    console.error(err);
  }
}

async function loadUsers() {
  try {
    const users = await request(api.users);
    renderUsers(users);
  } catch (err) {
    console.error(err);
  }
}

function renderStats(data) {
  const items = [
    ["订单总数", data.totalOrders],
    ["待结算", data.draftOrders],
  ];
  if (data.settledOrders !== undefined && (hasPerm("settlement:view") || hasPerm("order:settle"))) {
    items.push(["待收订单", data.settledOrders]);
  }
  if (data.receivableFee !== undefined && (hasPerm("settlement:view") || hasPerm("order:settle"))) {
    items.push(["待结应收", money(data.receivableFee)]);
  }
  if (data.paidFee !== undefined && (hasPerm("order:pay") || hasPerm("settlement:view"))) {
    items.push(["已收金额", money(data.paidFee)]);
  }
  document.querySelector("#stats").innerHTML = items
    .map(([label, value]) => `<div class="stat"><span>${label}</span><strong>${value}</strong></div>`)
    .join("");
}

function renderOrders(orders) {
  document.querySelector("#orderCount").textContent = `${orders.length} 单`;
  document.querySelector("#orderRows").innerHTML = orders
    .map((order) => {
      const canSettle = order.status === "draft" && hasPerm("order:settle");
      const canPay = order.status === "settled" && hasPerm("order:pay");
      const canCancel = (order.status === "draft" || order.status === "settled") && hasPerm("order:cancel");
      const canRefund = order.status === "paid" && hasPerm("order:refund");
      return `
        <tr>
          <td>
            <strong>${escapeHtml(order.orderNo)}</strong>
            <div class="route">${fmtTime(order.createdAt)}</div>
          </td>
          <td>
            ${escapeHtml(order.customerName)}
            <div class="route">${vehicleText[order.vehicleType] || order.vehicleType}${order.urgent ? " / 加急" : ""}</div>
          </td>
          <td>
            ${escapeHtml(order.origin)}
            <div class="route">到 ${escapeHtml(order.destination)}，${order.distanceKm} km，${order.weightKg} kg</div>
          </td>
          <td>
            <div class="fee">${money(order.totalFee)}</div>
            <div class="route">基础 ${money(order.baseFee)} / 里程 ${money(order.distanceFee)} / 重量 ${money(order.weightFee)}</div>
          </td>
          <td><span class="tag ${order.status}">${stateText[order.status]}</span></td>
          <td>
            <div class="actions">
              ${canSettle ? `<button onclick="settleOrder('${order.id}')">生成结算单</button>` : ""}
              ${canPay ? `<button class="secondary" onclick="payOrder('${order.id}')">确认收款</button>` : ""}
              ${canRefund ? `<button class="secondary" onclick="refundOrder('${order.id}')">退款审批</button>` : ""}
              ${canCancel ? `<button class="warn" onclick="cancelOrder('${order.id}')">取消</button>` : ""}
            </div>
          </td>
        </tr>
      `;
    })
    .join("");
}

function renderSettlements(items) {
  document.querySelector("#settlementList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无结算单</p>`
      : items
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.settlementNo)}</span>
                <span>${money(item.receivableFee)}</span>
              </div>
              <p>${escapeHtml(item.customerName)} / ${escapeHtml(item.orderNo)}</p>
              <p>${
                item.status === "paid" ? "已收款" :
                item.status === "refunded" ? "已退款" : "待收款"
              }，${fmtTime(item.createdAt)}</p>
              ${item.refundReason ? `<p class="route">退款原因：${escapeHtml(item.refundReason)}（${escapeHtml(item.refundedBy)}）</p>` : ""}
            </div>
          `,
          )
          .join("");
}

function renderAuditLogs(items) {
  document.querySelector("#auditList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无记录</p>`
      : items
          .slice(0, 20)
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.action)}</span>
                <span>${fmtTime(item.createdAt)}</span>
              </div>
              <p>${escapeHtml(item.message)}</p>
              ${item.userName ? `<p class="route">操作人：${escapeHtml(item.userName)}</p>` : ""}
            </div>
          `,
          )
          .join("");
}

function renderAuditFullLogs(items) {
  document.querySelector("#auditFullList").innerHTML =
    items.length === 0
      ? `<p class="message">暂无记录</p>`
      : items
          .map(
            (item) => `
            <div class="item">
              <div class="item-head">
                <span>${escapeHtml(item.action)}</span>
                <span>${fmtTime(item.createdAt)}</span>
              </div>
              <p>${escapeHtml(item.message)}</p>
              ${item.userName ? `<p class="route">操作人：${escapeHtml(item.userName)}</p>` : ""}
              ${item.orderId ? `<p class="route">订单ID：${escapeHtml(item.orderId)}</p>` : ""}
            </div>
          `,
          )
          .join("");
}

function renderPricing(pricing) {
  const form = document.getElementById("pricingForm");
  form.baseBike.value = pricing.baseFeeByVehicle?.bike || 0;
  form.baseVan.value = pricing.baseFeeByVehicle?.van || 0;
  form.baseTruck.value = pricing.baseFeeByVehicle?.truck || 0;
  form.perKmRate.value = pricing.perKMRate || 0;
  form.weightFreeLimit.value = pricing.weightFreeLimit || 0;
  form.perKgOverRate.value = pricing.perKGOverRate || 0;
  form.urgentRate.value = pricing.urgentSurchargeRate || 0;
  document.getElementById("pricingUpdatedAt").textContent = fmtTime(pricing.updatedAt);
  document.getElementById("pricingUpdatedBy").textContent = pricing.updatedBy || "-";
}

function renderUsers(users) {
  document.querySelector("#userRows").innerHTML = users
    .map((user) => `
      <tr>
        <td><strong>${escapeHtml(user.username)}</strong></td>
        <td>${escapeHtml(user.name)}</td>
        <td>
          <select onchange="changeUserRole('${user.id}', this.value)" ${user.id === currentUser?.userId ? "disabled" : ""}>
            <option value="dispatcher" ${user.role === "dispatcher" ? "selected" : ""}>调度员</option>
            <option value="finance" ${user.role === "finance" ? "selected" : ""}>财务</option>
            <option value="admin" ${user.role === "admin" ? "selected" : ""}>管理员</option>
          </select>
        </td>
        <td><span class="tag ${user.frozen ? "cancelled" : "paid"}">${user.frozen ? "已冻结" : "正常"}</span></td>
        <td>${fmtTime(user.createdAt)}</td>
        <td>
          <div class="actions">
            ${user.id !== currentUser?.userId ? `
              ${user.frozen
                ? `<button class="secondary small" onclick="unfreezeUser('${user.id}')">解冻</button>`
                : `<button class="warn small" onclick="freezeUser('${user.id}')">冻结</button>`
              }
            ` : ""}
          </div>
        </td>
      </tr>
    `)
    .join("");
}

async function settleOrder(id) {
  await runAction(() =>
    request(`${api.orders}/${id}/settle`, {
      method: "POST",
      body: JSON.stringify({ remark: "前端确认生成结算单" }),
    }),
  );
}

async function payOrder(id) {
  const paymentMethod = window.prompt("请输入收款方式", "bank");
  if (!paymentMethod) return;
  await runAction(() =>
    request(`${api.orders}/${id}/pay`, {
      method: "POST",
      body: JSON.stringify({ paymentMethod }),
    }),
  );
}

async function refundOrder(id) {
  const reason = window.prompt("请输入退款原因", "");
  if (!reason) return;
  await runAction(() =>
    request(`${api.orders}/${id}/refund`, {
      method: "POST",
      body: JSON.stringify({ reason }),
    }),
  );
}

async function cancelOrder(id) {
  if (!window.confirm("确认取消该订单？")) return;
  await runAction(() => request(`${api.orders}/${id}/cancel`, { method: "POST" }));
}

async function changeUserRole(userId, role) {
  if (!window.confirm(`确认修改该用户角色为${roleText[role] || role}？用户将被强制下线重新登录。`)) {
    loadUsers();
    return;
  }
  try {
    await request(`${api.users}/${userId}/role`, {
      method: "POST",
      body: JSON.stringify({ role }),
    });
    alert("角色修改成功");
    loadUsers();
  } catch (err) {
    loadUsers();
  }
}

async function freezeUser(userId) {
  if (!window.confirm("确认冻结该用户？用户将无法登录。")) return;
  try {
    await request(`${api.users}/${userId}/freeze`, { method: "POST" });
    alert("账户已冻结");
    loadUsers();
  } catch (err) {
    console.error(err);
  }
}

async function unfreezeUser(userId) {
  if (!window.confirm("确认解冻该用户？")) return;
  try {
    await request(`${api.users}/${userId}/unfreeze`, { method: "POST" });
    alert("账户已解冻");
    loadUsers();
  } catch (err) {
    console.error(err);
  }
}

async function exportSettlements() {
  try {
    const blob = await request(api.exportSettlements);
    const url = window.URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = `settlements_${new Date().toISOString().slice(0, 10)}.csv`;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    window.URL.revokeObjectURL(url);
  } catch (err) {
    console.error(err);
  }
}

async function runAction(action) {
  try {
    await action();
    const hash = window.location.hash.substring(1) || "orders";
    if (hash === "orders") {
      if (hasPerm("settlement:view") || hasPerm("audit:view")) {
        await loadAll();
      } else {
        await loadOrdersOnly();
      }
    } else if (hash === "settlements") {
      await loadAll();
    } else if (hash === "audit") {
      await loadAuditLogs();
    }
  } catch (err) {
    if (!err.silent && err.message !== "权限不足") {
      alert(err.message);
    }
  }
}

async function login(username, password) {
  const data = await request(api.login, {
    method: "POST",
    body: JSON.stringify({ username, password }),
  });
  currentUser = data;
  userPermissions = data.permissions || [];
  sessionStorage.setItem("currentUser", JSON.stringify(currentUser));
  showAppPage();
}

async function logout() {
  try {
    await request(api.logout, { method: "POST" });
  } catch (err) {
    console.error(err);
  }
  currentUser = null;
  userPermissions = [];
  sessionStorage.removeItem("currentUser");
  window.location.reload();
}

async function checkSession() {
  const saved = sessionStorage.getItem("currentUser");
  if (saved) {
    try {
      currentUser = JSON.parse(saved);
      const data = await request(api.me);
      currentUser.permissions = data.permissions;
      userPermissions = data.permissions || [];
      showAppPage();
      return true;
    } catch (err) {
      currentUser = null;
      userPermissions = [];
      sessionStorage.removeItem("currentUser");
    }
  }
  showLoginPage();
  return false;
}

document.getElementById("loginForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.currentTarget;
  const msg = document.getElementById("loginMsg");
  try {
    msg.textContent = "";
    await login(form.username.value, form.password.value);
  } catch (err) {
    msg.textContent = err.message;
  }
});

document.getElementById("logoutBtn").addEventListener("click", logout);
document.getElementById("refreshBtn").addEventListener("click", () => {
  const hash = window.location.hash.substring(1) || "orders";
  if (hash === "orders") {
    if (hasPerm("settlement:view") || hasPerm("audit:view")) {
      loadAll();
    } else {
      loadOrdersOnly();
    }
  } else if (hash === "settlements") {
    loadAll();
  } else if (hash === "audit") {
    loadAuditLogs();
  } else if (hash === "pricing") {
    loadPricing();
  } else if (hash === "users") {
    loadUsers();
  }
});

document.getElementById("exportBtn").addEventListener("click", exportSettlements);

document.getElementById("orderForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.currentTarget;
  const formData = new FormData(form);
  const payload = {
    customerName: formData.get("customerName"),
    origin: formData.get("origin"),
    destination: formData.get("destination"),
    vehicleType: formData.get("vehicleType"),
    distanceKm: Number(formData.get("distanceKm")),
    weightKg: Number(formData.get("weightKg")),
    urgent: formData.get("urgent") === "on",
    remark: formData.get("remark"),
  };
  const msg = document.querySelector("#formMsg");
  try {
    await request(api.orders, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    form.vehicleType.value = "van";
    form.distanceKm.value = "12";
    form.weightKg.value = "180";
    msg.textContent = "订单已创建，费用已计算。";
    if (hasPerm("settlement:view") || hasPerm("audit:view")) {
      await loadAll();
    } else {
      await loadOrdersOnly();
    }
  } catch (err) {
    if (!err.silent && err.message !== "权限不足") {
      msg.textContent = err.message;
    }
  }
});

document.getElementById("pricingForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.currentTarget;
  const formData = new FormData(form);
  const payload = {
    baseFeeByVehicle: {
      bike: Number(formData.get("baseBike")),
      van: Number(formData.get("baseVan")),
      truck: Number(formData.get("baseTruck")),
    },
    perKMRate: Number(formData.get("perKmRate")),
    weightFreeLimit: Number(formData.get("weightFreeLimit")),
    perKGOverRate: Number(formData.get("perKgOverRate")),
    urgentSurchargeRate: Number(formData.get("urgentRate")),
  };
  const msg = document.querySelector("#pricingMsg");
  try {
    await request(api.pricing, { method: "POST", body: JSON.stringify(payload) });
    msg.textContent = "费率配置已保存。";
    await loadPricing();
  } catch (err) {
    if (err.message !== "权限不足") {
      msg.textContent = err.message;
    }
  }
});

document.getElementById("userForm").addEventListener("submit", async (e) => {
  e.preventDefault();
  const form = e.currentTarget;
  const formData = new FormData(form);
  const payload = {
    username: formData.get("username"),
    password: formData.get("password"),
    name: formData.get("name"),
    role: formData.get("role"),
  };
  const msg = document.querySelector("#userMsg");
  try {
    await request(api.users, { method: "POST", body: JSON.stringify(payload) });
    form.reset();
    msg.textContent = "用户创建成功。";
    await loadUsers();
  } catch (err) {
    if (err.message !== "权限不足") {
      msg.textContent = err.message;
    }
  }
});

window.addEventListener("hashchange", () => {
  const hash = window.location.hash.substring(1) || "orders";
  showView(hash);
});

checkSession();
