import { useState } from "react";
import { createRoot } from "react-dom/client";
import { A2UICard } from "./Card";
import { owner, sponsored } from "./samples";
import "./card.css";
import "./preview.css";

function Preview() {
  const [theme, setTheme] = useState("light");
  return (
    <main data-theme={theme}>
      <div className="page">
        <header>
          <strong>Allagio</strong>
          <div role="group" aria-label="Theme">
            {["light", "dark"].map(mode => (
              <button key={mode} aria-pressed={mode === theme} onClick={() => setTheme(mode)}>
                {mode === "light" ? "Light" : "Dark"}
              </button>
            ))}
          </div>
        </header>
        <h1>Placement preview</h1>
        <div className="spread">
          <div>
            <p className="caption">Owner approval</p>
            <A2UICard message={owner} />
          </div>
          <div>
            <p className="caption">Reader view</p>
            <A2UICard message={sponsored} />
            <a className="article" href="wordpress.html">View in a WordPress article <span aria-hidden="true">→</span></a>
          </div>
        </div>
      </div>
    </main>
  );
}

createRoot(document.getElementById("root")!).render(<Preview />);
