(() => {
  const productSearch = document.querySelector("[data-product-search-form]");
  if (productSearch) {
    const results = document.getElementById("admin-products-body");
    const loading = document.getElementById("admin-products-loading");
    const errorMessage = document.getElementById("admin-products-search-error");
    let timer;
    let controller;
    let version = 0;
    const search = (immediate = false) => {
      clearTimeout(timer);
      controller?.abort();
      const requestVersion = ++version;
      const url = new URL(productSearch.action);
      url.search = new URLSearchParams(new FormData(productSearch)).toString();
      loading.hidden = false;
      errorMessage.hidden = true;
      results.setAttribute("aria-busy", "true");
      timer = setTimeout(async () => {
        controller = new AbortController();
        try {
          const response = await fetch(url, { headers: { "HX-Request": "true" }, signal: controller.signal });
          if (!response.ok) throw new Error("Search failed");
          const html = await response.text();
          if (requestVersion !== version) return;
          results.innerHTML = html;
          window.htmx?.process(results);
          const count = results.querySelector("[data-result-count]")?.dataset.resultCount;
          if (count !== undefined) document.getElementById("admin-products-total").textContent = count;
          history.replaceState(history.state, "", url);
        } catch (error) {
          if (error.name !== "AbortError" && requestVersion === version) {
            errorMessage.textContent = "Search couldn’t load. Please try again or reload the page.";
            errorMessage.hidden = false;
          }
        } finally {
          if (requestVersion === version) {
            loading.hidden = true;
            results.removeAttribute("aria-busy");
          }
        }
      }, immediate ? 0 : 300);
    };
    productSearch.addEventListener("input", (event) => { if (!event.isComposing) search(); });
    productSearch.addEventListener("compositionend", () => search());
    productSearch.addEventListener("change", () => search(true));
    productSearch.addEventListener("search", () => search(true));
    productSearch.addEventListener("submit", (event) => { event.preventDefault(); search(true); });
  }

  const looksLikeMarkup = (value) => /[<>`]|javascript:|data:\s*text\/html/i.test(String(value || ""));
  document.querySelector(".admin-product-form")?.addEventListener("submit", (event) => {
    const form = event.currentTarget;
    const checks = [
      ["name", "product name"],
      ["description", "description"],
      ["new_category", "category name"],
      ["size_label", "size"],
      ["weight_label", "pack name"],
    ];
    for (const [field, label] of checks) {
      for (const input of form.querySelectorAll('[name="' + field + '"]')) {
        if (!String(input.value || "").trim()) continue;
        if (looksLikeMarkup(input.value)) {
          event.preventDefault();
          alert("HTML and scripts are not allowed in the " + label);
          input.focus();
          return;
        }
      }
    }
  });

  document.querySelectorAll("[data-password-toggle]").forEach((btn) => {
    const input = document.getElementById(btn.getAttribute("aria-controls") || "admin-password");
    if (!input) return;
    const show = btn.querySelector(".eye-show");
    const hide = btn.querySelector(".eye-hide");
    btn.addEventListener("click", () => {
      const open = input.type === "password";
      input.type = open ? "text" : "password";
      btn.setAttribute("aria-label", open ? "Hide password" : "Show password");
      if (show) show.hidden = open;
      if (hide) hide.hidden = !open;
    });
  });

  const nav = document.querySelector(".admin-nav");
  if (nav) watchOrders(nav);

  const customCategory = document.querySelector("[data-new-category]");
  const categorySelect = document.querySelector("[data-category-select]");
  const groupField = document.querySelector("[data-category-group]");
  const groupSelect = document.querySelector("[data-category-group-select]");

  const normalizeCategory = (value) =>
    value.trim().toUpperCase().replace(/[\s-]+/g, "_").replace(/_+/g, "_").replace(/^_|_$/g, "");

  const builtinCategory = (token) => {
    if (!categorySelect) return "";
    const option = [...categorySelect.options].find((o) => o.value === token);
    return option && option.dataset.builtin === "true" ? token : "";
  };

  const optionFieldset = document.querySelector("[data-category-options]");
  // "picked" is the set of options the form submits — a picked option means its
  // section below is open. Toggles add or remove one option at a time.
  const PICK_ORDER = ["sizes", "colors", "flavors", "volume", "weights", "cans"];
  const picked = new Set();
  const extraPicked = new Set();
  const optionBox = (name) => optionFieldset?.querySelector(`[name="opt_${name}"]`) || null;
  const optionOn = (name) => !!optionBox(name);
  PICK_ORDER.forEach((name) => {
    if (optionOn(name)) picked.add(name);
  });
  optionFieldset?.querySelectorAll('input[name="opt_extra"]').forEach((input) => {
    if (input.value) extraPicked.add(input.value);
  });
  const syncOptionToggles = () => {
    optionFieldset?.querySelectorAll("[data-option-toggle], [data-extra-name]").forEach((btn) => {
      const extraName = btn.getAttribute("data-extra-name") || "";
      const on = extraName ? extraPicked.has(extraName) : picked.has(btn.getAttribute("data-option-toggle") || "");
      btn.classList.toggle("is-on", on);
      btn.setAttribute("aria-pressed", on ? "true" : "false");
    });
  };
  const syncPickedInputs = () => {
    PICK_ORDER.forEach((name) => {
      const box = optionBox(name);
      if (picked.has(name)) {
        if (!box) {
          const input = document.createElement("input");
          input.type = "hidden";
          input.name = `opt_${name}`;
          input.value = "1";
          optionFieldset?.appendChild(input);
        }
      } else {
        box?.remove();
      }
    });
    optionFieldset?.querySelectorAll('input[name="opt_extra"]').forEach((input) => input.remove());
    extraPicked.forEach((name) => {
      const input = document.createElement("input");
      input.type = "hidden";
      input.name = "opt_extra";
      input.value = name;
      optionFieldset?.appendChild(input);
    });
    syncOptionToggles();
  };
  syncOptionToggles();
  const setOption = (name, on) => {
    if (on) picked.add(name);
    else picked.delete(name);
  };
  const setAllOptions = (on) => {
    if (on) PICK_ORDER.forEach((name) => picked.add(name));
    else {
      picked.clear();
      extraPicked.clear();
    }
    syncPickedInputs();
  };
  const hasCustomCategory = () => normalizeCategory(customCategory?.value || "") !== "";

  // Filled in once the variant sections are wired up below.
  let syncOptionsFromCategory = () => {};
  let refreshVariantSections = () => {};

  // Remember the category that came from the server. Editing a saved custom
  // category must not wipe the options it was saved with.
  const customAtLoad = normalizeCategory(customCategory?.value || "");
  let lastCustomToken = customAtLoad;

  const syncCustomCategory = () => {
    const token = normalizeCategory(customCategory?.value || "");
    if (categorySelect) categorySelect.required = !token;
    if (!token) {
      lastCustomToken = "";
      if (groupField) groupField.hidden = true;
      if (groupSelect) {
        groupSelect.disabled = true;
        groupSelect.required = false;
        groupSelect.value = "";
      }
      syncOptionsFromCategory();
      refreshVariantSections();
      return;
    }
    // Typing an existing category name (PETS PERFUME) behaves like choosing it
    // from the list, so its size/volume/flavour sections stay in sync.
    const builtin = builtinCategory(token);
    if (builtin) {
      lastCustomToken = "";
      if (categorySelect && categorySelect.value !== builtin) {
        categorySelect.value = builtin;
        categorySelect.dispatchEvent(new Event("change"));
      }
      if (groupField) groupField.hidden = true;
      if (groupSelect) {
        groupSelect.disabled = true;
        groupSelect.required = false;
        groupSelect.value = "";
      }
      syncOptionsFromCategory();
      refreshVariantSections();
      return;
    }
    if (groupField) groupField.hidden = false;
    if (groupSelect) {
      groupSelect.disabled = false;
      groupSelect.required = true;
    }
    // Reusing an existing custom category: select it so its saved options and
    // shop section are reused instead of starting from an empty set.
    const existingCustom = [...(categorySelect?.options || [])].find((o) => o.value === token);
    if (existingCustom) {
      lastCustomToken = token;
      if (categorySelect && categorySelect.value !== token) categorySelect.value = token;
      if (groupSelect && !groupSelect.value && existingCustom.dataset.group) {
        groupSelect.value = existingCustom.dataset.group;
      }
      syncOptionsFromCategory();
      refreshVariantSections();
      return;
    }
    // Starting a brand-new category: clear the boxes so the defaults of the
    // category currently in the dropdown are not silently applied to it.
    if (token !== lastCustomToken) setAllOptions(false);
    lastCustomToken = token;
    // The hidden category dropdown only needs a valid value; the server stores
    // the typed name. Do not dispatch change here or the boxes reset again.
    if (categorySelect) {
      const plain = [...categorySelect.options].find(
        (o) =>
          o.dataset.sizeOptions === "false" &&
          o.dataset.weightOptions === "false" &&
          o.dataset.canOptions === "false" &&
          o.dataset.volumeOptions === "false" &&
          o.dataset.colorOptions === "false" &&
          o.dataset.flavorOptions === "false"
      );
      if (plain && categorySelect.value !== plain.value) {
        categorySelect.value = plain.value;
      }
    }
    refreshVariantSections();
  };

  customCategory?.addEventListener("input", syncCustomCategory);
  syncCustomCategory();

  const MAX_PHOTOS = 5;
  document.querySelectorAll("[data-gallery]").forEach((gallery) => {
    const input = gallery.querySelector("[data-images-input]");
    const btn = gallery.querySelector("[data-images-btn]");
    const grid = gallery.querySelector("[data-gallery-grid]") || gallery;
    if (!input) return;

    const items = () => [...grid.querySelectorAll("[data-gallery-item]")]
      .filter((el) => !el.hasAttribute("data-gallery-new"));
    const totalItems = () => grid.querySelectorAll("[data-gallery-item]").length;

    function refresh() {
      const count = totalItems();
      if (btn) btn.hidden = count >= MAX_PHOTOS;
    }

    function syncFiles(files) {
      const dt = new DataTransfer();
      files.forEach((f) => dt.items.add(f));
      input.files = dt.files;
      [...grid.querySelectorAll("[data-gallery-item][data-gallery-new]")]
        .forEach((el, i) => el.dataset.galleryIndex = String(i));
    }

    gallery.addEventListener("click", (e) => {
      const remove = e.target.closest("[data-gallery-remove]");
      if (!remove) return;
      const item = remove.closest("[data-gallery-item]");
      if (!item) return;
      if (item.hasAttribute("data-gallery-new")) {
        const files = Array.from(input.files || []);
        files.splice(Number(item.dataset.galleryIndex || 0), 1);
        syncFiles(files);
      }
      item.remove();
      refresh();
    });

    input.addEventListener("change", () => {
      const files = Array.from(input.files || []);
      const room = MAX_PHOTOS - items().length;
      const chosen = files.slice(0, room);
      if (files.length > room) {
        alert("You can add up to " + MAX_PHOTOS + " photos per product.");
        syncFiles(chosen);
      }
      grid.querySelectorAll("[data-gallery-item][data-gallery-new]").forEach((el) => el.remove());
      chosen.forEach((file, i) => {
        const item = document.createElement("div");
        item.className = "admin-gallery-item";
        item.setAttribute("data-gallery-item", "");
        item.setAttribute("data-gallery-new", "");
        item.dataset.galleryIndex = String(i);
        item.innerHTML =
          '<img src="' + URL.createObjectURL(file) + '" alt="New photo">' +
          '<button type="button" class="admin-gallery-remove" data-gallery-remove aria-label="Remove photo">×</button>';
        grid.appendChild(item);
      });
      refresh();
    });

    refresh();
  });

  const variants = document.querySelector("[data-variants]");
  if (variants) {
    const category = document.querySelector("[data-category-select]");
    const optionData = () => category?.selectedOptions[0]?.dataset || {};
    // With the checkbox panel present it is the source of truth; the selected
    // option's dataset only seeds it when the category changes.
    const supports = (box, key) => (optionFieldset ? optionOn(box) : optionData()[key] === "true");
    const supportsSizes = () => supports("sizes", "sizeOptions");
    const requiresSizes = () => supportsSizes() && optionData().sizeRequired === "true";
    const accessorySizing = () =>
      supportsSizes() && (hasCustomCategory() ? true : optionData().sizeKind === "accessory");
    const supportsWeights = () => supports("weights", "weightOptions");
    const supportsCans = () => supports("cans", "canOptions");
    const supportsVolume = () => supports("volume", "volumeOptions");
    const supportsFlavors = () => supports("flavors", "flavorOptions");
    const supportsColors = () => supports("colors", "colorOptions");
    const packUnit = () => {
      if (hasCustomCategory()) return { one: "piece", many: "pieces" };
      return optionData().packUnit === "can"
        ? { one: "can", many: "cans" }
        : { one: "piece", many: "pieces" };
    };
    const sizesSection = variants.querySelector('[data-variant-section="sizes"]');
    const volumeSection = variants.querySelector('[data-variant-section="volume"]');
    const weightSection = variants.querySelector('[data-variant-section="weight"]');
    const cansSection = variants.querySelector('[data-variant-section="cans"]');
    const flavorsSection = variants.querySelector('[data-variant-section="flavors"]');
    const colorsSection = variants.querySelector('[data-variant-section="colors"]');
    const baseFields = document.querySelector("[data-base-fields]");
    const unitPriceField = document.querySelector("[data-unit-price-field]");
    const stockField = document.querySelector("[data-stock-field]");
    const priceLabel = document.querySelector("[data-price-label]");
    const priceHint = document.querySelector("[data-price-hint]");
    const quantityLabel = document.querySelector("[data-quantity-label]");
    const stockHint = document.querySelector("[data-stock-hint]");
    const stockInput = document.querySelector("[data-stock-input]");

    function showSection(section, show) {
      if (!section) return;
      section.hidden = !show;
      section.querySelectorAll("input, button").forEach((el) => {
        el.disabled = !show;
      });
    }

    function naira(n) {
      const v = Math.round(Number(n) || 0);
      const neg = v < 0;
      const s = String(Math.abs(v));
      let out = "₦";
      for (let i = 0; i < s.length; i++) {
        if (i > 0 && (s.length - i) % 3 === 0) out += ",";
        out += s[i];
      }
      return neg ? "-" + out : out;
    }

    function syncWeightRow(row) {
      const kind = row.querySelector("[data-weight-kind]");
      const bagFields = row.querySelector("[data-weight-bag-fields]");
      const bag = row.querySelector("[data-weight-bag]");
      const customWrap = row.querySelector("[data-weight-custom-wrap]");
      const kgWrap = row.querySelector("[data-weight-kg-wrap]");
      const kgInput = row.querySelector('[name="weight_kg"]');
      const isBag = kind?.value === "bag";
      if (bagFields) bagFields.hidden = !isBag;
      if (kgWrap) kgWrap.hidden = isBag;
      if (kgInput) kgInput.required = !isBag;
      const isCustom = isBag && bag?.value === "__custom__";
      if (customWrap) customWrap.hidden = !isCustom;
    }
    function syncWeightRows() {
      weightSection?.querySelectorAll(".admin-weight-row").forEach(syncWeightRow);
    }

    function syncPerCan() {
      cansSection?.querySelectorAll(".admin-variant-row").forEach((row) => {
        const el = row.querySelector("[data-per-can]");
        if (!el) return;
        const cans = parseInt(row.querySelector('[name="pack_cans"]')?.value, 10);
        const price = parseFloat(row.querySelector('[name="pack_price"]')?.value);
        if (!cans || cans < 1 || Number.isNaN(price) || price < 0) {
          el.textContent = "Price per " + packUnit().one + " shows here";
          return;
        }
        el.textContent = naira(price / cans) + " / " + packUnit().one;
      });
    }

    function syncSizeCopy() {
      const accessory = accessorySizing();
      const legend = sizesSection?.querySelector("[data-size-legend]");
      const hint = sizesSection?.querySelector("[data-size-hint]");
      const empty = sizesSection?.querySelector('[data-variant-empty="sizes"]');
      if (legend) legend.textContent = accessory ? "Sizes (optional)" : "Product sizes";
      if (hint) {
        hint.textContent = accessory
          ? "Add options only when this item comes in more than one size. Use millimetres for chains (3 mm, 4 mm) or clothing sizes (M, L, XL). Each option has its own price and stock. Leave this empty for one-size items."
          : "Add each size with its own price and stock. Customers choose a size before adding to cart.";
      }
      if (empty && !sizesSection.querySelector(".admin-variant-row")) {
        empty.textContent = requiresSizes() ? "Add at least one size." : "No sizes yet — the unit price above is used.";
      }
      const placeholder = accessory ? "e.g. 3 mm or XL" : "e.g. Medium · 90 × 60 cm";
      sizesSection?.querySelectorAll('[name="size_label"]').forEach((input) => {
        input.placeholder = placeholder;
      });
      const templateInput = variants.querySelector('[data-variant-template="sizes"] [name="size_label"]');
      if (templateInput) templateInput.placeholder = placeholder;
    }

    function syncPackCopy() {
      const unit = packUnit();
      const canned = unit.one === "can";
      const toggle = optionFieldset?.querySelector('[data-option-toggle="cans"]');
      if (toggle) toggle.textContent = canned ? "Can packs" : "Pieces & packs";
      const legend = cansSection?.querySelector("[data-pack-legend]");
      if (legend) legend.textContent = canned ? "Can packs" : "Pieces & packs";
      const hint = cansSection?.querySelector("[data-pack-hint]");
      if (hint) {
        hint.textContent = canned
          ? "Enter the pack price. A ₦15,000 6-can pack shows as ₦2,500 / can to customers."
          : "Enter the pack price. A ₦15,000 pack of 10 shows as ₦1,500 / piece to customers.";
      }
      cansSection?.querySelectorAll("[data-pack-units-label]").forEach((el) => {
        el.textContent = canned ? "Cans per pack" : "Pieces per pack";
      });
      cansSection?.querySelectorAll("[data-pack-add]").forEach((el) => {
        el.textContent = canned ? "+ Add can pack" : "+ Add pack";
      });
      const empty = cansSection?.querySelector("[data-pack-empty]");
      if (empty) {
        empty.textContent = canned
          ? "No can packs — the single-can price is used."
          : "No packs — the single-piece price is used.";
      }
      const packSizeField = document.querySelector("[data-pack-size-field]");
      if (packSizeField) {
        packSizeField.hidden = !canned;
        const input = packSizeField.querySelector("input");
        if (input) input.disabled = !canned;
      }
    }

    function syncFields() {
      syncPackCopy();
      const hasPacks = supportsCans();
      const cannedUnit = packUnit().one === "can";
      const hasSizeRows = supportsSizes() && sizesSection.querySelectorAll(".admin-variant-row").length > 0;
      const hasVolumeRows = supportsVolume() && volumeSection?.querySelectorAll(".admin-variant-row").length > 0;
      const hasWeights = supportsWeights() && weightSection.querySelectorAll(".admin-variant-row").length > 0;
      const piecesPerPack = parseInt(document.querySelector('[name="pieces_per_pack"]')?.value, 10) || 0;
      const bagSize = parseFloat(document.querySelector('[name="bag_size_kg"]')?.value) || 0;
      const bagStock = hasWeights && bagSize > 0;
      const derivedPrice = hasWeights || hasSizeRows || hasVolumeRows;
      if (baseFields) baseFields.hidden = hasSizeRows || hasVolumeRows;
      showSection(unitPriceField, !derivedPrice);
      showSection(stockField, !hasSizeRows && !hasVolumeRows);
      if (priceLabel) priceLabel.textContent = cannedUnit ? "Single can price (₦)" : hasPacks ? "Single piece price (₦)" : "Price per unit (₦)";
      if (priceHint) {
        priceHint.hidden = derivedPrice;
        priceHint.textContent = cannedUnit
          ? "The price of one can. Add optional multi-can packs below."
          : hasPacks
            ? "The price of one piece. Add optional packs below."
            : "The price customers pay for one unit.";
      }
      if (quantityLabel) quantityLabel.textContent = hasWeights ? (bagStock ? "Bags in stock" : "Stock (kg)") : cannedUnit ? (piecesPerPack > 0 ? "Packs in stock" : "Pieces in stock") : hasPacks ? "Pieces in stock" : "Quantity in stock";
      if (stockInput) {
        const fractional = hasWeights || (cannedUnit && piecesPerPack > 0);
        stockInput.step = fractional ? "0.001" : "1";
        stockInput.inputMode = fractional ? "decimal" : "numeric";
      }
      if (stockHint) {
        stockHint.hidden = hasSizeRows || hasVolumeRows;
        stockHint.textContent = hasWeights
          ? bagStock
            ? "Enter how many bags you have, e.g. 30. A 3 kg portion uses 3 ÷ bag size."
            : "Enter the total kg in stock, or set a bag size above to count bags."
          : cannedUnit
            ? piecesPerPack > 0
              ? "Enter how many packs (cartons) you have, e.g. 4. Single tins and bundles are deducted as pieces."
              : "Enter how many pieces (tins) you have, or set pieces per pack to count packs."
            : hasPacks
              ? "Enter the total number of pieces in stock, e.g. 40 for four 10-piece packs."
              : "Enter how many units you have in stock.";
      }
      syncPerCan();
      syncWeightRows();
    }

    function syncCategory() {
      const canned = supportsCans();
      const hasSizes = supportsSizes();
      const hasVolume = supportsVolume();
      showSection(volumeSection, hasVolume);
      showSection(weightSection, supportsWeights());
      showSection(cansSection, canned);
      showSection(flavorsSection, supportsFlavors());
      showSection(colorsSection, supportsColors());
      showSection(sizesSection, hasSizes);
      variants.querySelectorAll("[data-extra-section]").forEach((section) => {
        showSection(section, extraPicked.has(section.getAttribute("data-extra-section") || ""));
      });
      if (hasSizes && requiresSizes() && !sizesSection.querySelector(".admin-variant-row")) {
        sizesSection.querySelector('[data-variant-rows="sizes"]').appendChild(variants.querySelector('[data-variant-template="sizes"]').content.firstElementChild.cloneNode(true));
      }
      if (hasVolume && !volumeSection.querySelector(".admin-variant-row")) {
        volumeSection.querySelector('[data-variant-rows="volume"]').appendChild(variants.querySelector('[data-variant-template="volume"]').content.firstElementChild.cloneNode(true));
      }
      syncSizeCopy();
      syncPackCopy();
      updateEmpty();
      syncFields();
    }

    function updateEmpty() {
      variants.querySelectorAll("[data-variant-rows]").forEach((rows) => {
        const key = rows.getAttribute("data-variant-rows");
        const empty = variants.querySelector('[data-variant-empty="' + key + '"]');
        if (empty) empty.hidden = rows.querySelectorAll(".admin-variant-row").length > 0;
      });
      variants.querySelectorAll("[data-tag-input]").forEach((root) => {
        const field = root.getAttribute("data-tag-input");
        const key = field === "color" ? "colors" : field === "flavor" ? "flavors" : "";
        const empty = key ? variants.querySelector('[data-variant-empty="' + key + '"]') : null;
        if (empty) empty.hidden = root.querySelectorAll(".admin-tag-chip").length > 0;
      });
      syncFields();
    }

    function splitTags(raw) {
      return String(raw || "")
        .split(/[,;\n]+/)
        .map((part) => part.trim())
        .filter(Boolean);
    }

    function initTagInput(root) {
      const field = root.getAttribute("data-tag-input");
      const max = Number(root.getAttribute("data-tag-max") || 20);
      const chips = root.querySelector("[data-tag-chips]");
      const entry = root.querySelector("[data-tag-entry]");
      const suggestions = root.querySelector("[data-tag-suggestions]");
      if (!field || !chips || !entry) return;

      const values = () => [...chips.querySelectorAll('input[name="' + field + '"]')].map((input) => input.value);
      const has = (name) => values().some((value) => value.toLowerCase() === name.toLowerCase());

      const syncSuggestions = () => {
        suggestions?.querySelectorAll("[data-tag-suggest]").forEach((btn) => {
          const on = has(btn.getAttribute("data-tag-suggest") || "");
          btn.classList.toggle("is-on", on);
          btn.setAttribute("aria-pressed", on ? "true" : "false");
        });
        updateEmpty();
      };

      const addBtn = root.querySelector("[data-tag-add]");
      const syncAdd = () => {
        if (addBtn) addBtn.disabled = !String(entry.value || "").trim();
      };
      const add = (name) => {
        name = String(name || "").trim();
        if (!name || has(name)) return false;
        if (/[<>`]|javascript:|data:\s*text\/html/i.test(name) || !/^[\p{L}\p{N}][\p{L}\p{N} .,'/+\-_()]{0,39}$/u.test(name)) {
          alert("Use letters, numbers and simple punctuation only — HTML and scripts are not allowed");
          return false;
        }
        if (name.length > 40) {
          alert("Each " + field + " must be 40 characters or fewer");
          return false;
        }
        if (values().length >= max) {
          alert("You can add up to " + max + " " + field + "s");
          return false;
        }
        const chip = document.createElement("span");
        chip.className = "admin-tag-chip";
        chip.append(name);
        const hidden = document.createElement("input");
        hidden.type = "hidden";
        hidden.name = field;
        hidden.value = name;
        const btn = document.createElement("button");
        btn.type = "button";
        btn.setAttribute("data-tag-remove", "");
        btn.setAttribute("aria-label", "Remove " + name);
        btn.textContent = "×";
        chip.append(hidden, btn);
        chips.appendChild(chip);
        syncSuggestions();
        return true;
      };

      const commitEntry = () => {
        splitTags(entry.value).forEach(add);
        entry.value = "";
        syncAdd();
      };

      entry.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === ",") {
          event.preventDefault();
          commitEntry();
        }
        if (event.key === "Backspace" && !entry.value) {
          chips.querySelector(".admin-tag-chip:last-child [data-tag-remove]")?.click();
        }
      });
      entry.addEventListener("input", () => {
        syncAdd();
        if (!/[,;]/.test(entry.value)) return;
        const parts = splitTags(entry.value);
        const keepLast = !/[,;]\s*$/.test(entry.value);
        const leftover = keepLast ? parts.pop() || "" : "";
        parts.forEach(add);
        entry.value = leftover;
        syncAdd();
      });
      entry.addEventListener("paste", (event) => {
        const text = event.clipboardData?.getData("text") || "";
        if (!/[,;\n]/.test(text)) return;
        event.preventDefault();
        splitTags(text).forEach(add);
      });
      entry.addEventListener("blur", commitEntry);
      root.closest("form")?.addEventListener("submit", commitEntry);
      root.addEventListener("click", (event) => {
        if (event.target.closest("[data-tag-add]")) {
          if (addBtn?.disabled) return;
          commitEntry();
          return;
        }
        const suggest = event.target.closest("[data-tag-suggest]");
        if (suggest) {
          const name = suggest.getAttribute("data-tag-suggest") || "";
          if (has(name)) {
            [...chips.querySelectorAll(".admin-tag-chip")].find((chip) =>
              chip.querySelector('input[name="' + field + '"]')?.value.toLowerCase() === name.toLowerCase()
            )?.querySelector("[data-tag-remove]")?.click();
            return;
          }
          add(name);
          return;
        }
        const remove = event.target.closest("[data-tag-remove]");
        if (remove) {
          remove.closest(".admin-tag-chip")?.remove();
          syncSuggestions();
        }
      });
      syncAdd();
      syncSuggestions();
    }
    variants.querySelectorAll("[data-tag-input]").forEach(initTagInput);

    variants.addEventListener("input", () => {
      syncFields();
    });
    variants.addEventListener("change", (event) => {
      const row = event.target.closest(".admin-weight-row");
      if (row && (event.target.closest("[data-weight-kind]") || event.target.closest("[data-weight-bag]"))) {
        syncWeightRow(row);
      }
    });

    variants.addEventListener("click", (e) => {
      const add = e.target.closest("[data-variant-add]");
      if (add) {
        const key = add.getAttribute("data-variant-add");
        const rows = variants.querySelector('[data-variant-rows="' + key + '"]');
        const template = variants.querySelector('[data-variant-template="' + key + '"]');
        if (!rows || !template) return;
        const row = template.content.firstElementChild.cloneNode(true);
        rows.appendChild(row);
        if (row.classList.contains("admin-weight-row")) syncWeightRow(row);
        updateEmpty();
        const first = row.querySelector("input, select");
        if (first) first.focus();
        return;
      }
      const remove = e.target.closest("[data-variant-remove]");
      if (remove) {
        const row = remove.closest(".admin-variant-row");
        if (row) row.remove();
        updateEmpty();
      }
    });

    function extraSection(name) {
      return [...variants.querySelectorAll("[data-extra-section]")].find(
        (section) => section.getAttribute("data-extra-section") === name
      );
    }
    function ensureExtra(name) {
      const toggles = optionFieldset?.querySelector("[data-option-toggles]");
      if (toggles && ![...toggles.querySelectorAll("[data-extra-name]")].some((btn) => btn.getAttribute("data-extra-name") === name)) {
        const btn = document.createElement("button");
        btn.type = "button";
        btn.className = "admin-option-toggle";
        btn.setAttribute("data-extra-name", name);
        btn.setAttribute("aria-pressed", "false");
        btn.textContent = name;
        toggles.appendChild(btn);
      }
      if (extraSection(name)) return;
      const template = variants.querySelector("[data-extra-section-template]");
      if (!template) return;
      const section = template.content.firstElementChild.cloneNode(true);
      section.setAttribute("data-extra-section", name);
      const legend = section.querySelector("legend");
      if (legend) legend.textContent = name;
      const tag = section.querySelector("[data-tag-input]");
      if (tag) tag.setAttribute("data-tag-input", "extra_value:" + name);
      const entry = section.querySelector("[data-tag-entry]");
      if (entry) entry.placeholder = "Type " + name + " choices";
      const colors = variants.querySelector('[data-variant-section="colors"]');
      if (colors) colors.after(section);
      else variants.appendChild(section);
      if (tag) initTagInput(tag);
    }
    function pruneExtras() {
      optionFieldset?.querySelectorAll("[data-extra-name]").forEach((btn) => {
        if (!extraPicked.has(btn.getAttribute("data-extra-name") || "")) btn.remove();
      });
      variants.querySelectorAll("[data-extra-section]").forEach((section) => {
        if (!extraPicked.has(section.getAttribute("data-extra-section") || "")) section.remove();
      });
    }
    function applyOptionBoxes() {
      if (!optionFieldset) return;
      const data = optionData();
      setAllOptions(false);
      setOption("sizes", data.sizeOptions === "true");
      setOption("colors", data.colorOptions === "true");
      setOption("flavors", data.flavorOptions === "true");
      setOption("volume", data.volumeOptions === "true");
      setOption("weights", data.weightOptions === "true");
      setOption("cans", data.canOptions === "true");
      String(data.extraOptions || "")
        .split("||")
        .map((name) => name.trim())
        .filter(Boolean)
        .forEach((name) => {
          extraPicked.add(name);
          ensureExtra(name);
        });
      pruneExtras();
      syncPickedInputs();
    }
    syncOptionsFromCategory = applyOptionBoxes;
    refreshVariantSections = () => {
      syncCategory();
      updateEmpty();
    };

    if (category) {
      category.addEventListener("change", () => {
        if (!hasCustomCategory()) applyOptionBoxes();
        syncCategory();
      });
    }
    const variantSectionsFor = (optionName) => ({
      sizes: sizesSection,
      colors: colorsSection,
      flavors: flavorsSection,
      volume: volumeSection,
      weights: weightSection,
      cans: cansSection,
    })[optionName];
    const variantTemplatesFor = (optionName) => ({
      sizes: "sizes",
      colors: "colors",
      flavors: "flavors",
      volume: "volume",
      weights: "weight",
      cans: "cans",
    })[optionName];
    // Picking an option opens its section — give row-based options one ready
    // row, and jump to colour/flavour chips so the admin can type a list.
    const ensurePickedRow = (optionName) => {
      const section = variantSectionsFor(optionName);
      const template = variants.querySelector(`[data-variant-template="${variantTemplatesFor(optionName)}"]`);
      if (!section || !template || section.hidden) return;
      if (section.querySelector(".admin-variant-row")) return;
      const rows = section.querySelector("[data-variant-rows]");
      if (!rows) return;
      const row = template.content.firstElementChild.cloneNode(true);
      rows.appendChild(row);
      updateEmpty();
      const first = row.querySelector("input");
      if (first) first.focus();
    };
    const revealPickedSection = (optionName) => {
      const tagField = optionName === "colors" ? "color" : optionName === "flavors" ? "flavor" : "";
      if (tagField) {
        const section = variantSectionsFor(optionName);
        section?.scrollIntoView({ behavior: "smooth", block: "center" });
        section?.querySelector("[data-tag-entry]")?.focus();
        return;
      }
      ensurePickedRow(optionName);
      variantSectionsFor(optionName)?.scrollIntoView({ behavior: "smooth", block: "center" });
    };

    const reservedExtra = /^(size|sizes|color|colors|colour|colours|flavor|flavors|flavour|flavours|volume|ml|bag|bags|kg|weight|weights|can|cans|pack|packs)$/i;
    const extraNameInput = optionFieldset?.querySelector("[data-extra-new]");
    const extraAddBtn = optionFieldset?.querySelector("[data-extra-add]");
    const syncExtraAdd = () => {
      if (extraAddBtn) extraAddBtn.disabled = !(extraNameInput?.value || "").trim();
    };
    extraNameInput?.addEventListener("input", syncExtraAdd);
    extraNameInput?.addEventListener("change", syncExtraAdd);
    syncExtraAdd();
    const addNamedExtra = () => {
      const input = extraNameInput;
      const name = (input?.value || "").trim().replace(/\s+/g, " ");
      if (!name) {
        syncExtraAdd();
        return;
      }
      if (/[<>`]|javascript:/i.test(name) || !/^[\p{L}\p{N}][\p{L}\p{N} _-]{0,39}$/u.test(name)) {
        alert("Option names can use letters, numbers, spaces and hyphens only — HTML and scripts are not allowed");
        return;
      }
      if (extraPicked.size >= 8) {
        alert("You can add up to 8 extra options");
        return;
      }
      if (reservedExtra.test(name)) {
        alert("That option already has a button above. Turn that one on instead.");
        return;
      }
      if ([...extraPicked].some((existing) => existing.toLowerCase() === name.toLowerCase())) {
        extraPicked.add([...extraPicked].find((existing) => existing.toLowerCase() === name.toLowerCase()));
      } else {
        extraPicked.add(name);
        ensureExtra(name);
      }
      if (input) input.value = "";
      syncExtraAdd();
      syncPickedInputs();
      syncCategory();
      extraSection(name)?.scrollIntoView({ behavior: "smooth", block: "center" });
      extraSection(name)?.querySelector("[data-tag-entry]")?.focus();
    };
    optionFieldset?.addEventListener("click", (event) => {
      if (event.target.closest("[data-extra-add]")) {
        if (extraAddBtn?.disabled) return;
        addNamedExtra();
        return;
      }
      const extraBtn = event.target.closest("[data-extra-name]");
      if (extraBtn) {
        const name = extraBtn.getAttribute("data-extra-name") || "";
        if (!name) return;
        const turningOn = !extraPicked.has(name);
        if (turningOn) extraPicked.add(name);
        else extraPicked.delete(name);
        syncPickedInputs();
        syncCategory();
        if (turningOn) {
          extraSection(name)?.scrollIntoView({ behavior: "smooth", block: "center" });
          extraSection(name)?.querySelector("[data-tag-entry]")?.focus();
        }
        return;
      }
      const toggle = event.target.closest("[data-option-toggle]");
      if (!toggle) return;
      const name = toggle.getAttribute("data-option-toggle") || "";
      if (!name) return;
      const turningOn = !picked.has(name);
      if (turningOn) picked.add(name);
      else picked.delete(name);
      syncPickedInputs();
      syncCategory();
      if (turningOn) revealPickedSection(name);
    });
    optionFieldset?.querySelector("[data-extra-new]")?.addEventListener("keydown", (event) => {
      if (event.key === "Enter") {
        event.preventDefault();
        addNamedExtra();
      }
    });
    // When a bag or pack size is set for the first time, the stock field
    // switches from kg/pieces to bags/packs. Convert the number already typed
    // so 30 kg does not silently become 30 bags.
    const convertStockOnModeChange = (input, parse, factor) => {
      if (!input || !stockInput) return;
      input.dataset.prevValue = String(parse(input.value) || 0);
      input.addEventListener("change", () => {
        const cur = parse(input.value) || 0;
        const prev = parse(input.dataset.prevValue) || 0;
        const n = parseFloat(stockInput.value) || 0;
        if (prev <= 0 && cur > 0) {
          stockInput.value = String(Math.round((n / factor(cur)) * 1000) / 1000);
        } else if (prev > 0 && cur <= 0) {
          stockInput.value = String(Math.round(n * factor(prev) * 1000) / 1000);
        }
        input.dataset.prevValue = String(cur);
        syncFields();
      });
    };
    convertStockOnModeChange(document.querySelector('[name="bag_size_kg"]'), parseFloat, (v) => v);
    convertStockOnModeChange(document.querySelector('[name="pieces_per_pack"]'), (v) => parseInt(v, 10) || 0, (v) => v);

    if (!hasCustomCategory()) applyOptionBoxes();
    syncCategory();
    updateEmpty();
    syncCustomCategory();
  }

  function watchOrders(nav) {
    const soundBtn = nav.querySelector("[data-order-sound]");
    const badge = nav.querySelector("[data-order-badge]");
    const ordersLink = badge ? badge.closest("a") : null;
    let audioCtx = null;
    let armed = false;
    let unseen = 0;

    function audio() {
      if (!audioCtx) audioCtx = new AudioContext();
      return audioCtx;
    }

    function chime() {
      if (!armed) return;
      const ctx = audio();
      if (ctx.state === "suspended") ctx.resume();
      const now = ctx.currentTime;
      [523.25, 659.25, 783.99].forEach((freq, i) => {
        const osc = ctx.createOscillator();
        const gain = ctx.createGain();
        osc.type = "sine";
        osc.frequency.value = freq;
        const start = now + i * 0.11;
        gain.gain.setValueAtTime(0.0001, start);
        gain.gain.exponentialRampToValueAtTime(0.16, start + 0.02);
        gain.gain.exponentialRampToValueAtTime(0.0001, start + 0.38);
        osc.connect(gain).connect(ctx.destination);
        osc.start(start);
        osc.stop(start + 0.4);
      });
    }

    function arm() {
      armed = true;
      const ctx = audio();
      if (ctx.state === "suspended") ctx.resume();
      if (soundBtn) {
        soundBtn.textContent = "Alerts on";
        soundBtn.classList.add("is-on");
      }
      if ("Notification" in window && Notification.permission === "default") {
        Notification.requestPermission();
      }
    }

    if (soundBtn) {
      soundBtn.addEventListener("click", () => {
        arm();
        chime();
      });
    }

    function money(n) {
      return "₦" + Math.round(Number(n) || 0).toLocaleString("en-NG");
    }

    function show(note) {
      unseen += 1;
      if (badge) {
        badge.hidden = false;
        badge.textContent = String(unseen);
      }
      document.title = "New order " + note.reference;

      let box = document.querySelector("[data-order-alert]");
      if (!box) {
        box = document.createElement("div");
        box.className = "admin-order-alert";
        box.setAttribute("data-order-alert", "");
        box.setAttribute("role", "status");
        document.body.appendChild(box);
      }
      const who = note.name ? note.name : "A customer";
      box.innerHTML =
        "<p><strong>New order " + escapeText(note.reference) + "</strong><br>" +
        escapeText(who) + " · " + money(note.total) + "</p>" +
        '<a href="/admin/orders/' + encodeURIComponent(note.reference) + '">Open order</a>' +
        '<button type="button" data-order-dismiss>Dismiss</button>';
      const dismiss = box.querySelector("[data-order-dismiss]");
      if (dismiss) dismiss.addEventListener("click", () => box.remove());

      chime();
      if (document.hidden && "Notification" in window && Notification.permission === "granted") {
        const n = new Notification("New order " + note.reference, {
          body: who + " placed an order · " + money(note.total),
        });
        n.onclick = () => {
          window.focus();
          window.location.href = "/admin/orders/" + encodeURIComponent(note.reference);
        };
      }
    }

    if (ordersLink) {
      ordersLink.addEventListener("click", () => {
        unseen = 0;
        if (badge) badge.hidden = true;
      });
    }

    const stream = new EventSource("/admin/orders/live");
    stream.addEventListener("order", (event) => {
      try {
        show(JSON.parse(event.data));
      } catch (_) { /* ignore a bad event */ }
    });
  }

  function escapeText(value) {
    return String(value || "").replace(/[&<>"']/g, (ch) => ({
      "&": "&amp;",
      "<": "&lt;",
      ">": "&gt;",
      '"': "&quot;",
      "'": "&#39;",
    }[ch]));
  }

  document.querySelectorAll("[data-discount-toggle]").forEach((toggle) => {
    const field = toggle.closest(".admin-discount-field");
    const input = field?.querySelector("[data-discount-input]");
    if (!input) return;
    const sync = () => { input.disabled = !toggle.checked; };
    toggle.addEventListener("change", sync);
    input.addEventListener("input", () => {
      if (Number(input.value) > 0) toggle.checked = true;
      sync();
    });
    sync();
  });
})();
