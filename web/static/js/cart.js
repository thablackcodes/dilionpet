/**
 * Frontend cart — localStorage only.
 * Backend validates prices/stock when the customer places an order.
 */
(() => {
  const KEY = "dilionpet_cart_v1";
  const ORDERS_KEY = "dilionpet_orders_v1";
  const TTL_MS = 7 * 24 * 60 * 60 * 1000;

  const money = (n) => {
    const v = Math.round(Number(n) || 0);
    const neg = v < 0;
    const s = String(Math.abs(v));
    let out = "₦";
    for (let i = 0; i < s.length; i++) {
      if (i > 0 && (s.length - i) % 3 === 0) out += ",";
      out += s[i];
    }
    return neg ? "-" + out : out;
  };

  const empty = () => ({ expiresAt: Date.now() + TTL_MS, items: [] });

  const load = () => {
    try {
      const raw = localStorage.getItem(KEY);
      if (!raw) return empty();
      const data = JSON.parse(raw);
      if (!data || !Array.isArray(data.items)) return empty();
      if (data.expiresAt && Date.now() > data.expiresAt) {
        localStorage.removeItem(KEY);
        return empty();
      }
      return data;
    } catch {
      return empty();
    }
  };

  const save = (cart) => {
    cart.expiresAt = Date.now() + TTL_MS;
    localStorage.setItem(KEY, JSON.stringify(cart));
    window.dispatchEvent(new CustomEvent("dilion:cart", { detail: cart }));
    return cart;
  };

  const count = (cart = load()) =>
    cart.items.reduce((n, i) => n + (i.qty || 0), 0);

  const subtotal = (cart = load()) =>
    cart.items.reduce((n, i) => n + (i.price || 0) * (i.qty || 0), 0);

  const add = ({ id, name, price, image, perkg, qty = 1 }) => {
    if (!id) return load();
    const cart = load();
    const existing = cart.items.find((i) => i.id === id);
    const q = Math.max(1, parseInt(qty, 10) || 1);
    if (existing) existing.qty += q;
    else cart.items.push({ id, name, price: Number(price) || 0, image: image || "", perkg: perkg === "1", qty: q });
    return save(cart);
  };

  const setQty = (id, qty) => {
    const cart = load();
    const q = parseInt(qty, 10);
    if (!q || q <= 0) {
      cart.items = cart.items.filter((i) => i.id !== id);
    } else {
      const item = cart.items.find((i) => i.id === id);
      if (item) item.qty = q;
    }
    return save(cart);
  };

  const remove = (id) => setQty(id, 0);

  const clear = () => {
    localStorage.removeItem(KEY);
    window.dispatchEvent(new CustomEvent("dilion:cart", { detail: empty() }));
  };

  const showToast = (msg, type = "ok") => {
    const el = document.getElementById("toast");
    if (!el) return;
    el.innerHTML = `<div class="toast toast-${type}" role="status">${msg}</div>`;
    const toast = el.querySelector(".toast");
    setTimeout(() => toast && toast.remove(), 2200);
  };

  const renderBadge = (cart = load()) => {
    const badge = document.querySelector("#cart-badge");
    if (!badge) return;
    const n = count(cart);
    badge.textContent = String(n);
    badge.hidden = n === 0;
    if (n > 0) {
      badge.classList.add("cart-badge-pop");
      setTimeout(() => badge.classList.remove("cart-badge-pop"), 350);
    }
  };

  const renderCartPage = () => {
    const root = document.getElementById("cart-root");
    if (!root) return;
    const cart = load();
    if (!cart.items.length) {
      root.innerHTML = `
        <div class="cart-empty">
          <p class="cart-empty-title">Your cart is empty</p>
          <p class="cart-empty-copy">Browse the shop and add something for your dog.</p>
          <a class="btn btn-primary" href="/shop">Continue shopping</a>
        </div>`;
      return;
    }
    const n = count(cart);
    root.innerHTML = `
      <div class="cart-layout">
        <div class="cart-main">
          <div class="cart-table-head" aria-hidden="true">
            <span>Product</span>
            <span>Qty</span>
            <span>Total</span>
          </div>
          <ul class="cart-list">
            ${cart.items
              .map(
                (i) => `
              <li class="cart-row" data-id="${i.id}">
                <div class="cart-product">
                  ${i.image ? `<img src="${i.image}" alt="">` : `<span class="cart-thumb-empty" aria-hidden="true"></span>`}
                  <div class="cart-product-copy">
                    <h3>${escapeHtml(i.name)}</h3>
                    <p class="cart-unit">${money(i.price)} ${i.perkg ? "per kg" : "each"}</p>
                    <button type="button" class="cart-remove" data-cart-remove="${i.id}">Remove</button>
                  </div>
                </div>
                <div class="cart-qty" role="group" aria-label="Quantity">
                  <button type="button" class="qty-btn" data-cart-dec="${i.id}" aria-label="Decrease">−</button>
                  <input type="number" min="1" value="${i.qty}" data-cart-qty="${i.id}" aria-label="Quantity">
                  <button type="button" class="qty-btn" data-cart-inc="${i.id}" aria-label="Increase">+</button>
                </div>
                <p class="cart-line">${money(i.price * i.qty)}</p>
              </li>`
              )
              .join("")}
          </ul>
        </div>
        <aside class="cart-aside">
          <p class="cart-aside-label">Order summary</p>
          <div class="cart-aside-row">
            <span>${n} item${n === 1 ? "" : "s"}</span>
            <span>${money(subtotal(cart))}</span>
          </div>
          <div class="cart-aside-row cart-aside-total">
            <span>Subtotal</span>
            <strong>${money(subtotal(cart))}</strong>
          </div>
          <p class="cart-aside-note">Your cart stays on this device for up to 7 days.</p>
          <a class="btn btn-primary cart-checkout-btn" href="/checkout">Checkout</a>
          <a class="cart-keep-shopping" href="/shop">Keep shopping</a>
        </aside>
      </div>`;
  };

  const renderCheckout = () => {
    const summary = document.getElementById("checkout-summary-root");
    const form = document.getElementById("checkout-form");
    // Only run on the checkout page — otherwise empty carts redirect every page load.
    if (!summary && !form) return;

    const cart = load();
    if (!cart.items.length) {
      window.location.href = "/shop";
      return;
    }
    if (summary) {
      summary.innerHTML = `
        <p class="cart-aside-label">Order summary</p>
        <ul class="checkout-lines">
          ${cart.items
            .map(
              (i) => `<li><span>${i.qty}${i.perkg ? " kg" : "×"} ${escapeHtml(i.name)}</span><span>${money(i.price * i.qty)}</span></li>`
            )
            .join("")}
        </ul>
        <div class="cart-aside-row cart-aside-total">
          <span>Total</span>
          <strong>${money(subtotal(cart))}</strong>
        </div>
        <p class="cart-aside-note">Prefer pickup? Mention Mayfair or Aladanla when you order.</p>`;
    }
    if (form) {
      let itemsInput = form.querySelector('[name="cart_items"]');
      let totalInput = form.querySelector('[name="client_total"]');
      if (!itemsInput) {
        itemsInput = document.createElement("input");
        itemsInput.type = "hidden";
        itemsInput.name = "cart_items";
        form.appendChild(itemsInput);
      }
      if (!totalInput) {
        totalInput = document.createElement("input");
        totalInput.type = "hidden";
        totalInput.name = "client_total";
        form.appendChild(totalInput);
      }
      itemsInput.value = JSON.stringify(
        cart.items.map((i) => ({ id: i.id, qty: i.qty }))
      );
      totalInput.value = String(subtotal(cart));

      if (!form.dataset.cartBound) {
        form.dataset.cartBound = "1";
        form.addEventListener("submit", () => {
          const c = load();
          itemsInput.value = JSON.stringify(c.items.map((i) => ({ id: i.id, qty: i.qty })));
          totalInput.value = String(subtotal(c));
        });
      }
    }
  };

  const escapeHtml = (s) =>
    String(s)
      .replace(/&/g, "&amp;")
      .replace(/</g, "&lt;")
      .replace(/>/g, "&gt;")
      .replace(/"/g, "&quot;");

  const bindAddButtons = () => {
    document.querySelectorAll("[data-add-cart]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        if (btn.disabled || btn.classList.contains("is-oos")) return;
        const el = btn.closest("[data-product]") || btn;
        const qtyEl = el.querySelector("[data-qty]") || document.querySelector("[data-qty]");
        const qty = qtyEl ? qtyEl.value : btn.dataset.qty || 1;
        add({
          id: btn.dataset.id || el.dataset.id,
          name: btn.dataset.name || el.dataset.name,
          price: btn.dataset.price || el.dataset.price,
          image: btn.dataset.image || el.dataset.image,
          perkg: btn.dataset.perkg !== undefined ? btn.dataset.perkg : el.dataset.perkg,
          qty,
        });
        showToast("Added to cart", "ok");
        renderBadge();
      });
    });
  };

  document.addEventListener("click", (e) => {
    const inc = e.target.closest("[data-cart-inc]");
    if (inc) {
      const id = inc.getAttribute("data-cart-inc");
      const item = load().items.find((i) => i.id === id);
      setQty(id, (item ? item.qty : 0) + 1);
      renderCartPage();
      renderBadge();
      return;
    }
    const dec = e.target.closest("[data-cart-dec]");
    if (dec) {
      const id = dec.getAttribute("data-cart-dec");
      const item = load().items.find((i) => i.id === id);
      setQty(id, (item ? item.qty : 1) - 1);
      renderCartPage();
      renderBadge();
      return;
    }
    const removeBtn = e.target.closest("[data-cart-remove]");
    if (removeBtn) {
      remove(removeBtn.getAttribute("data-cart-remove"));
      renderCartPage();
      renderBadge();
    }
  });

  document.addEventListener("change", (e) => {
    const input = e.target.closest("[data-cart-qty]");
    if (!input) return;
    setQty(input.getAttribute("data-cart-qty"), input.value);
    renderCartPage();
    renderBadge();
  });

  window.addEventListener("dilion:cart", () => {
    renderBadge();
  });

  document.addEventListener("DOMContentLoaded", () => {
    if (document.body.dataset.clearCart === "1") clear();
    const orderRoot = document.querySelector("[data-order-id]");
    if (orderRoot?.dataset.orderId) {
      try {
        const raw = localStorage.getItem(ORDERS_KEY);
        const list = raw ? JSON.parse(raw) : [];
        const ids = Array.isArray(list) ? list : [];
        if (!ids.includes(orderRoot.dataset.orderId)) {
          ids.unshift(orderRoot.dataset.orderId);
          localStorage.setItem(ORDERS_KEY, JSON.stringify(ids.slice(0, 40)));
        }
      } catch {
        /* ignore */
      }
    }
    renderBadge();
    bindAddButtons();
    renderCartPage();
    renderCheckout();
  });

  // Re-bind after HTMX shop swaps
  document.body.addEventListener("htmx:afterSwap", () => {
    bindAddButtons();
  });

  window.DilionCart = { load, add, setQty, remove, clear, count, subtotal, money };
})();
