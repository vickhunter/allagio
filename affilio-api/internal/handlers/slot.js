(() => {
  const base = new URL(document.currentScript.src).origin;
  const quiet = { credentials: "omit", referrerPolicy: "origin" };
  const style = `
    :host { display: block; }
    :host([hidden]) { display: none; }
    aside { position: relative; padding: 14px 44px 14px 16px; border: 1px solid; border-radius: 10px; font: inherit; line-height: 1.4; }
    small { display: block; font-size: 0.8em; font-weight: 600; }
    a { display: block; color: inherit; font-weight: 700; }
    p { margin: 4px 0 0; }
    button { position: absolute; top: 4px; right: 4px; width: 36px; height: 36px; border: 0; background: none; color: inherit; font: inherit; font-size: 1.3em; cursor: pointer; }`;

  const make = (tag, text) => {
    const node = document.createElement(tag);
    node.textContent = text;
    return node;
  };

  customElements.get("allagio-slot") || customElements.define("allagio-slot", class extends HTMLElement {
    connectedCallback() {
      if (this.shadowRoot) return;
      this.hidden = true;
      this.attachShadow({ mode: "open" });
      this.fill(`${base}/slots/${encodeURIComponent(this.getAttribute("slot-id"))}`).catch(() => {});
    }

    async fill(url) {
      const reply = await fetch(url, quiet);
      if (reply.status !== 200) return;
      const card = await reply.json();
      const box = document.createElement("aside");
      box.setAttribute("aria-label", card.label);
      const link = make("a", card.title);
      link.href = card.url;
      link.target = "_blank";
      link.rel = "sponsored noopener noreferrer";
      const close = make("button", "\u00d7");
      close.type = "button";
      close.setAttribute("aria-label", "Close");
      close.addEventListener("click", () => this.remove());
      box.append(make("small", card.label), link);
      if (card.text) box.append(make("p", card.text));
      box.append(close);
      this.shadowRoot.append(make("style", style), box);
      this.hidden = false;
      const watch = new IntersectionObserver((entries) => {
        if (!entries.some((entry) => entry.isIntersecting)) return;
        watch.disconnect();
        fetch(card.seen_url, { ...quiet, method: "POST", keepalive: true }).catch(() => {});
      }, { threshold: 0.5 });
      watch.observe(box);
    }
  });
})();
