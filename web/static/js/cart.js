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
      data.items.forEach((i) => {
        i.cans = Number(i.cans) || 0;
        i.weight = Number(i.weight) || 0;
        if (!i.key) i.key = itemKey(i.id, i.cans, i.weight, i.size, i.flavor, i.color, i.weightLabel, i.extras, i.volumeML);
      });
      return data;
    } catch {
      return empty();
    }
  };

  const extraKey = (extras) =>
    (extras || [])
      .map((extra) => (extra.name || "") + "=" + (extra.value || ""))
      .sort()
      .join("|");

  const itemKey = (id, cans, weight, size, flavor, color, weightLabel, extras, volumeML) => {
    const bits = [id];
    if (size) bits.push("s" + size);
    if (volumeML) bits.push("v" + volumeML);
    if (cans > 0) bits.push("c" + cans);
    if (weightLabel) bits.push("wl" + weightLabel);
    else if (weight > 0) bits.push("w" + weight);
    if (flavor) bits.push("f" + flavor);
    if (color) bits.push("col" + color);
    const extraBits = extraKey(extras);
    if (extraBits) bits.push("x" + extraBits);
    return bits.join(":");
  };

  const unitLabel = (i) => {
    const flavor = i.flavor ? `Flavour: ${escapeHtml(i.flavor)}` : "";
    const color = i.color ? `Color: ${escapeHtml(i.color)}` : "";
    const extraLine = (i.extras || [])
      .filter((extra) => extra.name && extra.value)
      .map((extra) => escapeHtml(extra.name) + ": " + escapeHtml(extra.value))
      .join(" · ");
    const extras = [flavor, color, extraLine].filter(Boolean).join(" · ");
    if (i.size) return `Size: ${escapeHtml(i.size)}${extras ? " · " + extras : ""}`;
    if (i.volumeML) return `${escapeHtml(String(i.volumeML))} ml${extras ? " · " + extras : ""}`;
    if (i.cans > 0) return `${money(i.price / i.cans)} / ${escapeHtml(i.packUnit || "can")}${extras ? " · " + extras : ""}`;
    if (i.weight > 0) return `per ${escapeHtml(i.weightLabel || (i.weight + " kg"))}${extras ? " · " + extras : ""}`;
    if (extras) return extras;
    return i.perkg ? "per kg" : "each";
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

  const add = ({ id, name, price, image, perkg, cans, weight, weightLabel = "", size = "", volumeML = 0, flavor = "", color = "", extras = [], qty = 1 }) => {
    if (!id) return load();
    const cart = load();
    const c = Math.max(0, parseInt(cans, 10) || 0);
    const w = Math.max(0, parseFloat(weight) || 0);
    const vol = Math.max(0, parseInt(volumeML, 10) || 0);
    const key = itemKey(id, c, w, size, flavor, color, weightLabel, extras, vol);
    const existing = cart.items.find((i) => i.key === key);
    const q = Math.max(1, parseInt(qty, 10) || 1);
    if (existing) existing.qty += q;
    else cart.items.push({ key, id, name, price: Number(price) || 0, image: image || "", perkg: perkg === "1", cans: c, weight: w, weightLabel, size, volumeML: vol, flavor, color, extras, qty: q });
    return save(cart);
  };

  const setQty = (key, qty) => {
    const cart = load();
    const q = parseInt(qty, 10);
    if (!q || q <= 0) {
      cart.items = cart.items.filter((i) => i.key !== key);
    } else {
      const item = cart.items.find((i) => i.key === key);
      if (item) item.qty = q;
    }
    return save(cart);
  };

  const remove = (key) => setQty(key, 0);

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
          <p class="cart-empty-copy">Browse the shop and add something for your pet.</p>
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
              <li class="cart-row" data-key="${i.key}">
                <div class="cart-product">
                  ${i.image ? `<img src="${thumbUrl(i.image)}" alt="">` : `<span class="cart-thumb-empty" aria-hidden="true"></span>`}
                  <div class="cart-product-copy">
                    <h3>${escapeHtml(i.name)}${i.size ? ` <span class="cart-pack">${escapeHtml(i.size)}</span>` : ""}${i.flavor ? ` <span class="cart-pack">${escapeHtml(i.flavor)}</span>` : ""}${i.color ? ` <span class="cart-pack">${escapeHtml(i.color)}</span>` : ""}${(i.extras || []).map((extra) => extra.value ? ` <span class="cart-pack">${escapeHtml(extra.name)}: ${escapeHtml(extra.value)}</span>` : "").join("")}${i.cans > 0 ? ` <span class="cart-pack">${i.cans}-${escapeHtml(i.packUnit || "can")} pack</span>` : ""}${i.weight > 0 ? ` <span class="cart-pack">${escapeHtml(i.weightLabel || (i.weight + " kg"))}</span>` : ""}</h3>
                    <p class="cart-unit">${money(i.price)} ${unitLabel(i)}</p>
                    <button type="button" class="cart-remove" data-cart-remove="${i.key}">Remove</button>
                  </div>
                </div>
                <div class="cart-qty" role="group" aria-label="Quantity">
                  <button type="button" class="qty-btn" data-cart-dec="${i.key}" aria-label="Decrease">−</button>
                  <input type="number" min="1" value="${i.qty}" data-cart-qty="${i.key}" aria-label="Quantity">
                  <button type="button" class="qty-btn" data-cart-inc="${i.key}" aria-label="Increase">+</button>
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
            .map((i) => {
              const extras = [i.size, i.flavor, i.color, ...(i.extras || []).map((extra) => extra.value ? `${extra.name}: ${extra.value}` : ""), i.cans > 0 ? `${i.cans}-${i.packUnit || "can"} pack` : "", i.weight > 0 ? (i.weightLabel || `${i.weight} kg`) : ""].filter(Boolean);
              const label = extras.length
                ? `${i.qty} × ${escapeHtml(i.name)} (${extras.map(escapeHtml).join(" · ")})`
                : `${i.qty}${i.perkg ? " kg" : "×"} ${escapeHtml(i.name)}`;
              return `<li><span>${label}</span><span>${money(i.price * i.qty)}</span></li>`;
            })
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
        cart.items.map((i) => ({ id: i.id, qty: i.qty, cans: i.cans || 0, weight: i.weight || 0, weightLabel: i.weightLabel || "", size: i.size || "", volumeML: i.volumeML || 0, flavor: i.flavor || "", color: i.color || "", extras: i.extras || [] }))
      );
      totalInput.value = String(subtotal(cart));

      if (!form.dataset.cartBound) {
        form.dataset.cartBound = "1";
        form.addEventListener("submit", () => {
          const c = load();
          itemsInput.value = JSON.stringify(c.items.map((i) => ({ id: i.id, qty: i.qty, cans: i.cans || 0, weight: i.weight || 0, weightLabel: i.weightLabel || "", size: i.size || "", volumeML: i.volumeML || 0, flavor: i.flavor || "", color: i.color || "", extras: i.extras || [] })));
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

  // Cart rows are ≤96px; ask the photo endpoint for the small copy instead of
  // the web-sized one.
  const thumbUrl = (url) =>
    typeof url === "string" && url.startsWith("/media/products/") ? url + "?size=thumb" : url;

  const bindAddButtons = () => {
    document.querySelectorAll("[data-add-cart]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", (e) => {
        e.preventDefault();
        if (btn.disabled || btn.classList.contains("is-oos")) return;
        const el = btn.closest("[data-product]") || btn;
        const block = btn.closest("[data-pack-picker]");
        let cans = 0;
        let packUnit = "can";
        let weight = 0;
        let weightLabel = "";
        let size = "";
        let volumeML = 0;
        let flavor = "";
        let color = "";
        let extras = [];
        let price = btn.dataset.price || el.dataset.price;
        if (block) {
          if (block.dataset.packUnit) packUnit = block.dataset.packUnit;
          const sel = block.querySelector("[data-pack-cans]:checked, [data-weight-kg]:checked, [data-product-size]:checked, [data-product-volume]:checked");
          const flavorEl = block.querySelector("[data-product-flavor]:checked") || block.querySelector("input[type=hidden][data-product-flavor]");
          if (sel) {
            cans = parseInt(sel.dataset.packCans, 10) || 0;
            weight = parseFloat(sel.dataset.weightKg) || 0;
            weightLabel = sel.dataset.weightLabel || "";
            size = sel.dataset.productSize || "";
            volumeML = parseInt(sel.dataset.productVolume, 10) || 0;
            price = sel.dataset.packPrice || price;
          }
          if (flavorEl) flavor = flavorEl.dataset.productFlavor || flavorEl.value || "";
          const colorEl = block.querySelector("[data-product-color]:checked") || block.querySelector("input[type=hidden][data-product-color]");
          if (colorEl) color = colorEl.dataset.productColor || "";
          extras = [...block.querySelectorAll("[data-product-extra-name]:checked, input[type=hidden][data-product-extra-name]")]
            .map((el) => ({ name: el.dataset.productExtraName || "", value: el.dataset.productExtraValue || "" }))
            .filter((extra) => extra.name && extra.value);
          const extraGroups = [...block.querySelectorAll("fieldset")].filter((set) => set.querySelector("[data-product-extra-name]"));
          for (const group of extraGroups) {
            const choices = group.querySelectorAll("[data-product-extra-name]");
            if (choices.length > 1 && !group.querySelector("[data-product-extra-name]:checked")) {
              window.alert("Choose " + (group.querySelector("legend")?.textContent || "an option") + " before adding this product to your cart.");
              return;
            }
          }
          const flavorChoices = block.querySelectorAll("[data-product-flavor]");
          if (flavorChoices.length > 1 && !flavor) {
            window.alert("Choose a flavour before adding this product to your cart.");
            return;
          }
        }
        const qtyEl = el.querySelector("[data-qty]") || document.querySelector("[data-qty]");
        const qty = qtyEl ? qtyEl.value : btn.dataset.qty || 1;
        add({
          id: btn.dataset.id || el.dataset.id,
          name: btn.dataset.name || el.dataset.name,
          price,
          image: btn.dataset.image || el.dataset.image,
          perkg: btn.dataset.perkg !== undefined ? btn.dataset.perkg : el.dataset.perkg,
          cans,
          packUnit,
          weight,
          weightLabel,
          size,
          volumeML,
          flavor,
          color,
          extras,
          qty,
        });
        showToast("Added to cart", "ok");
        renderBadge();
      });
    });
  };

  const bindPackPickers = () => {
    document.querySelectorAll("[data-pack-picker]").forEach((block) => {
      if (block.dataset.packBound) return;
      block.dataset.packBound = "1";
      const qty = block.querySelector("[data-qty]");
      const stock = parseFloat(block.dataset.stock) || 0;
      const addButton = block.querySelector("[data-add-cart]");
      const sync = () => {
        if (!qty) return;
        const sel = block.querySelector("[data-pack-cans]:checked, [data-weight-kg]:checked, [data-product-size]:checked, [data-product-volume]:checked");
        const cans = sel ? parseInt(sel.dataset.packCans, 10) || 0 : 0;
        const weight = sel ? parseFloat(sel.dataset.weightKg) || 0 : 0;
        const perUnit = cans || weight || 1;
        const selectedStock = sel?.dataset.productSize || sel?.dataset.productVolume ? Number(sel.dataset.sizeStock) : stock;
        const max = Math.floor((selectedStock + 1e-9) / perUnit);
        qty.max = String(Math.max(1, max));
        qty.disabled = max < 1;
        if (addButton) addButton.disabled = max < 1;
        if (max < 1) qty.value = "1";
        else if (parseInt(qty.value, 10) > max) qty.value = String(max);
      };
      block.querySelectorAll("input[type=radio]").forEach((r) => r.addEventListener("change", sync));
      sync();
    });
  };

  document.addEventListener("click", (e) => {
    const inc = e.target.closest("[data-cart-inc]");
    if (inc) {
      const key = inc.getAttribute("data-cart-inc");
      const item = load().items.find((i) => i.key === key);
      setQty(key, (item ? item.qty : 0) + 1);
      renderCartPage();
      renderBadge();
      return;
    }
    const dec = e.target.closest("[data-cart-dec]");
    if (dec) {
      const key = dec.getAttribute("data-cart-dec");
      const item = load().items.find((i) => i.key === key);
      setQty(key, (item ? item.qty : 1) - 1);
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
    const orderRoot = document.querySelector("[data-order-id]");
    if (orderRoot?.dataset.orderId) {
      try {
        const raw = localStorage.getItem(ORDERS_KEY);
        const list = raw ? JSON.parse(raw) : [];
        const ids = Array.isArray(list) ? list : [];
        if (!ids.includes(orderRoot.dataset.orderId)) {
          if (document.body.dataset.clearCart === "1") clear();
          ids.unshift(orderRoot.dataset.orderId);
          localStorage.setItem(ORDERS_KEY, JSON.stringify(ids.slice(0, 40)));
        }
      } catch {
        /* ignore */
      }
    }
    renderBadge();
    bindAddButtons();
    bindPackPickers();
    renderCartPage();
    renderCheckout();
  });

  // Re-bind after HTMX shop swaps
  document.body.addEventListener("htmx:afterSwap", () => {
    bindAddButtons();
    bindPackPickers();
  });

  window.DilionCart = { load, add, setQty, remove, clear, count, subtotal, money };
})();
