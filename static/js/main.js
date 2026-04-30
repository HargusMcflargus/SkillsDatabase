(() => {
  const TOKEN_KEY = "skillsdb.jwt";
  const LOGIN_PATH = "/login";
  const PROTECTED = new Set(["/", "/skills", "/profile"]);

  const isProtected = (path) => {
    if (PROTECTED.has(path)) return true;
    if (path.startsWith("/skills/")) return true;
    return false;
  };

  const getToken = () => {
    try {
      return localStorage.getItem(TOKEN_KEY) || "";
    } catch {
      return "";
    }
  };

  const setToken = (token) => {
    try {
      localStorage.setItem(TOKEN_KEY, token);
    } catch {
      // ignore
    }
  };

  const clearToken = () => {
    try {
      localStorage.removeItem(TOKEN_KEY);
    } catch {
      // ignore
    }
  };

  const parseJwt = (token) => {
    try {
      const base64Url = token.split(".")[1];
      const base64 = base64Url.replace(/-/g, "+").replace(/_/g, "/");
      const jsonPayload = decodeURIComponent(
        atob(base64)
          .split("")
          .map((c) => "%" + ("00" + c.charCodeAt(0).toString(16)).slice(-2))
          .join(""),
      );
      return JSON.parse(jsonPayload);
    } catch {
      return null;
    }
  };

  const toLogin = (reason) => {
    const next = location.pathname + location.search + location.hash;
    const url = new URL(LOGIN_PATH, location.origin);
    url.searchParams.set("next", next);
    if (reason) url.searchParams.set("reason", reason);
    location.replace(url.toString());
  };

  const syncAuthUI = () => {
    const token = getToken();
    const signInLink = document.getElementById("signInLink");
    const signOutForm = document.getElementById("signOutForm");
    const authStatus = document.getElementById("authStatus");

    const loggedIn = Boolean(token);
    if (signInLink) signInLink.classList.toggle("hidden", loggedIn);
    if (signOutForm) signOutForm.classList.toggle("hidden", !loggedIn);
    if (authStatus) {
      authStatus.classList.toggle("hidden", !loggedIn);
      if (loggedIn) {
        const claims = parseJwt(token);
        if (claims?.email) {
          authStatus.textContent = claims.email;
        }
      }
    }
  };

  const apiFetch = async (path, init = {}) => {
    const token = getToken();
    const headers = new Headers(init.headers || {});
    if (token) headers.set("Authorization", `Bearer ${token}`);
    return await fetch(path, { ...init, headers });
  };

  const initHomeDashboard = () => {
    if (location.pathname !== "/") return;

    const latestEl = document.getElementById("dashLatestVersion");
    const topSkillsEl = document.getElementById("dashTopSkills");
    const topProficiencyEl = document.getElementById("dashTopProficiency");
    const profDistEl = document.getElementById("dashProfDist");
    const timelineEl = document.getElementById("dashVersionTimeline");

    const setLatest = (v) => {
      if (latestEl) latestEl.textContent = String(v ?? "—");
    };

    const renderTopSkills = (rows) => {
      if (!topSkillsEl) return;
      if (!rows?.length) {
        topSkillsEl.innerHTML =
          '<tr><td class="px-4 py-4 text-stone-500" colspan="2">No data.</td></tr>';
        return;
      }

      const loggedIn = Boolean(getToken());

      topSkillsEl.innerHTML = rows
        .map(
          (r) => {
            const skillName = escapeHtml(r.skillName);
            const skillLink = loggedIn
              ? `<a href="/skills/${escapeHtml(r.skillId)}" class="text-brand-600 hover:text-brand-700 hover:underline">${skillName}</a>`
              : skillName;

            return `
              <tr class="hover:bg-stone-50/60">
                <td class="px-4 py-3 font-medium text-stone-900">${skillLink}</td>
                <td class="px-4 py-3 text-stone-600 font-mono text-xs">${Number(
                  r.userCount ?? 0,
                )}</td>
              </tr>
            `;
          },
        )
        .join("");
    };

    const renderTopProficiency = (rows) => {
      if (!topProficiencyEl) return;
      if (!rows?.length) {
        topProficiencyEl.innerHTML =
          '<tr><td class="px-4 py-4 text-stone-500" colspan="2">No data.</td></tr>';
        return;
      }

      const loggedIn = Boolean(getToken());

      topProficiencyEl.innerHTML = rows
        .map(
          (r) => {
            const skillName = escapeHtml(r.skillName);
            const skillLink = loggedIn
              ? `<a href="/skills/${escapeHtml(r.skillId)}" class="text-brand-600 hover:text-brand-700 hover:underline">${skillName}</a>`
              : skillName;

            return `
              <tr class="hover:bg-stone-50/60">
                <td class="px-4 py-3 font-medium text-stone-900">${skillLink}</td>
                <td class="px-4 py-3 text-stone-600 font-mono text-xs">${Number(
                  r.avgProficiency ?? 0,
                ).toFixed(1)}</td>
              </tr>
            `;
          },
        )
        .join("");
    };

    const renderProfDist = (dist) => {
      if (!profDistEl) return;
      const values = [1, 2, 3, 4, 5].map((k) => Number(dist?.[String(k)] ?? 0));
      const max = Math.max(1, ...values);
      profDistEl.innerHTML = [1, 2, 3, 4, 5]
        .map((k, idx) => {
          const v = values[idx];
          const pct = Math.round((v / max) * 100);
          return `
          <div class="flex items-center gap-3">
            <div class="w-6 text-xs text-stone-500 font-mono">${k}</div>
            <div class="flex-1 h-2 rounded bg-stone-100 overflow-hidden">
              <div class="h-full bg-brand-500" style="width:${pct}%"></div>
            </div>
            <div class="w-10 text-right text-xs text-stone-500 font-mono">${v}</div>
          </div>
        `;
        })
        .join("");
    };

    const renderTimeline = (rows) => {
      if (!timelineEl) return;
      if (!rows?.length) {
        timelineEl.innerHTML =
          '<tr><td class="px-4 py-4 text-stone-500" colspan="2">No data.</td></tr>';
        return;
      }

      const loggedIn = Boolean(getToken());

      timelineEl.innerHTML = rows
        .map(
          (r) => {
            const versionText = escapeHtml(Number(r.versionId ?? 0));
            const versionLink = loggedIn
              ? `<a href="/versions/${versionText}" class="text-brand-600 hover:text-brand-700 hover:underline">${versionText}</a>`
              : versionText;

            return `
              <tr class="hover:bg-stone-50/60">
                <td class="px-4 py-3 font-mono text-stone-900 text-xs">${versionLink}</td>
                <td class="px-4 py-3 text-stone-600 font-mono text-xs">${Number(
                  r.rowCount ?? 0,
                )}</td>
              </tr>
            `;
          }
        )
        .join("");
    };

    const renderError = () => {
      if (topSkillsEl) {
        topSkillsEl.innerHTML =
          '<tr><td class="px-4 py-4 text-red-700" colspan="2">Failed to load.</td></tr>';
      }
      if (topProficiencyEl) {
        topProficiencyEl.innerHTML =
          '<tr><td class="px-4 py-4 text-red-700" colspan="2">Failed to load.</td></tr>';
      }
      if (profDistEl) profDistEl.innerHTML = '<div class="text-sm text-red-700">Failed to load.</div>';
      if (timelineEl) {
        timelineEl.innerHTML =
          '<tr><td class="px-4 py-4 text-red-700" colspan="2">Failed to load.</td></tr>';
      }
      setLatest("—");
    };

    const escapeHtml = (s) =>
      String(s ?? "").replace(/[&<>"']/g, (c) => {
        switch (c) {
          case "&":
            return "&amp;";
          case "<":
            return "&lt;";
          case ">":
            return "&gt;";
          case '"':
            return "&quot;";
          case "'":
            return "&#39;";
          default:
            return c;
        }
      });

    (async () => {
      try {
        const [summaryRes, topRes, topProfRes, distRes, timelineRes] = await Promise.all([
          fetch("/api/dashboard/summary"),
          fetch("/api/dashboard/top-skills?limit=10"),
          fetch("/api/dashboard/top-proficiency-skills?limit=10"),
          fetch("/api/dashboard/proficiency-dist"),
          fetch("/api/dashboard/version-timeline?limit=30"),
        ]);

        if (!summaryRes.ok || !topRes.ok || !topProfRes.ok || !distRes.ok || !timelineRes.ok) {
          renderError();
          return;
        }

        const summary = await summaryRes.json();
        const top = await topRes.json();
        const topProf = await topProfRes.json();
        const dist = await distRes.json();
        const timeline = await timelineRes.json();

        setLatest(summary?.latestVersionId ?? 0);
        renderTopSkills(top);
        renderTopProficiency(topProf);
        renderProfDist(dist?.dist);
        renderTimeline(timeline);
      } catch {
        renderError();
      }
    })();
  };

  const initSkillsUpsert = () => {
    if (location.pathname !== "/skills") return;

    (async () => {
      try {
        const res = await apiFetch("/api/user-skill", { method: "GET" });
        if (res.status === 401) {
          clearToken();
          toLogin("invalid_token");
          return;
        }
        if (!res.ok) return;
        const json = await res.json();
        const items = json?.items || {};
        document.querySelectorAll("[data-skill-id]").forEach((row) => {
          const skillId = row.getAttribute("data-skill-id");
          const input = row.querySelector("[data-proficiency]");
          if (!skillId || !input) return;
          const v = items[skillId];
          if (Number.isInteger(v)) input.value = String(v);
        });
      } catch { }
    })();

    document.addEventListener("click", async (e) => {
      const btn = e.target?.closest?.("[data-save]");
      if (!btn) return;

      const row = btn.closest("[data-skill-id]");
      const skillId = row?.getAttribute("data-skill-id") || "";
      const input = row?.querySelector?.("[data-proficiency]");
      const status = row?.querySelector?.("[data-status]");
      const value = Number(input?.value || 0);

      const setStatus = (msg, kind) => {
        if (!status) return;
        status.textContent = msg || "";
        status.className =
          "text-xs " +
          (kind === "error"
            ? "text-red-600"
            : kind === "ok"
              ? "text-green-700"
              : "text-stone-400");
      };

      if (!skillId) {
        setStatus("Missing skill id.", "error");
        return;
      }
      if (!Number.isInteger(value) || value < 1 || value > 5) {
        setStatus("Enter 1–5.", "error");
        return;
      }

      btn.disabled = true;
      setStatus("Saving…", "muted");
      try {
        const res = await apiFetch("/api/user-skill", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ skillId, proficiency: value }),
        });
        if (res.status === 401) {
          clearToken();
          toLogin("invalid_token");
          return;
        }
        if (!res.ok) {
          const msg = await res.text();
          setStatus(msg || "Save failed.", "error");
          return;
        }
        setStatus("Saved.", "ok");
      } catch {
        setStatus("Network error.", "error");
      } finally {
        btn.disabled = false;
      }
    });
  };

  // Auth guard: only protect selected UI routes (keeps / public, avoids login loops).
  const guard = async () => {
    if (!isProtected(location.pathname)) return;

    const token = getToken();
    if (!token) {
      toLogin("missing_token");
      return;
    }

    try {
      const res = await fetch("/api/skills", {
        headers: { Authorization: `Bearer ${token}` },
      });
      if (res.status === 401) {
        clearToken();
        toLogin("invalid_token");
      }
    } catch {}
  };

  // Login page wiring
  const initLogin = () => {
    if (location.pathname !== LOGIN_PATH) return;

    const form = document.getElementById("loginForm");
    const email = document.getElementById("email");
    const password = document.getElementById("password");
    const btn = document.getElementById("submitBtn");
    const alert = document.getElementById("loginAlert");

    const show = (type, msg) => {
      if (!alert) return;
      alert.className =
        "mt-4 rounded-lg px-4 py-3 text-sm border " +
        (type === "error"
          ? "bg-red-50 text-red-700 border-red-100"
          : "bg-green-50 text-green-700 border-green-100");
      alert.textContent = msg;
      alert.classList.remove("hidden");
    };

    const hide = () => alert && alert.classList.add("hidden");

    const url = new URL(location.href);
    if (url.searchParams.get("reason") === "missing_token") {
      show("error", "Please sign in to continue.");
    } else if (url.searchParams.get("reason") === "invalid_token") {
      show("error", "Your session expired. Please sign in again.");
    }

    if (!form) return;
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      hide();

      const emailVal = (email?.value || "").trim();
      const passVal = password?.value || "";
      if (!emailVal || !passVal) {
        show("error", "Email and password are required.");
        return;
      }

      btn && (btn.disabled = true);
      btn && (btn.textContent = "Signing in…");

      try {
        const res = await fetch("/api/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ email: emailVal, password: passVal }),
        });

        if (!res.ok) {
          const msg = await res.text();
          show("error", msg || "Login failed.");
          return;
        }

        const json = await res.json();
        const token = json?.token || "";
        if (!token) {
          show("error", "Login succeeded but no token returned.");
          return;
        }

        setToken(token);
        const next = url.searchParams.get("next") || "/users";
        location.assign(next);
      } catch {
        show("error", "Network error while logging in.");
      } finally {
        btn && (btn.disabled = false);
        btn && (btn.textContent = "Sign in");
      }
    });
  };

  // Signup page wiring
  const initSignup = () => {
    if (location.pathname !== "/signup") return;

    const form = document.getElementById("signupForm");
    const displayName = document.getElementById("displayName");
    const email = document.getElementById("signupEmail");
    const password = document.getElementById("signupPassword");
    const btn = document.getElementById("signupBtn");
    const alert = document.getElementById("signupAlert");

    const show = (type, msg) => {
      if (!alert) return;
      alert.className =
        "mt-4 rounded-lg px-4 py-3 text-sm border " +
        (type === "error"
          ? "bg-red-50 text-red-700 border-red-100"
          : "bg-green-50 text-green-700 border-green-100");
      alert.textContent = msg;
      alert.classList.remove("hidden");
    };

    const hide = () => alert && alert.classList.add("hidden");

    if (!form) return;
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      hide();

      const dn = (displayName?.value || "").trim();
      const em = (email?.value || "").trim();
      const pw = password?.value || "";
      if (!dn || !em || !pw) {
        show("error", "Display name, email, and password are required.");
        return;
      }

      btn && (btn.disabled = true);
      btn && (btn.textContent = "Creating…");

      try {
        const createRes = await fetch("/api/users", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ email: em, displayName: dn, password: pw }),
        });
        if (!createRes.ok) {
          const msg = await createRes.text();
          show("error", msg || "Signup failed.");
          return;
        }

        // Auto-login after successful signup
        const loginRes = await fetch("/api/login", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ email: em, password: pw }),
        });
        if (!loginRes.ok) {
          show("error", "Account created. Please sign in.");
          location.assign("/login");
          return;
        }

        const json = await loginRes.json();
        const token = json?.token || "";
        if (!token) {
          show("error", "Signed up but no token returned. Please sign in.");
          location.assign("/login");
          return;
        }

        setToken(token);
        location.assign("/users");
      } catch {
        show("error", "Network error while signing up.");
      } finally {
        btn && (btn.disabled = false);
        btn && (btn.textContent = "Create account");
      }
    });
  };

  // Profile page wiring
  const initProfile = () => {
    if (location.pathname !== "/profile") return;

    const form = document.getElementById("profileForm");
    const displayName = document.getElementById("profileDisplayName");
    const email = document.getElementById("profileEmail");
    const password = document.getElementById("profilePassword");
    const btn = document.getElementById("profileBtn");
    const alert = document.getElementById("profileAlert");

    const show = (type, msg) => {
      if (!alert) return;
      alert.className =
        "mt-4 rounded-lg px-4 py-3 text-sm border " +
        (type === "error"
          ? "bg-red-50 text-red-700 border-red-100"
          : "bg-green-50 text-green-700 border-green-100");
      alert.textContent = msg;
      alert.classList.remove("hidden");
    };

    const hide = () => alert && alert.classList.add("hidden");

    // Fetch existing data
    (async () => {
      try {
        const res = await apiFetch("/api/me");
        if (res.status === 401) {
          clearToken();
          toLogin("invalid_token");
          return;
        }
        if (!res.ok) {
          show("error", "Failed to load profile data.");
          return;
        }
        const data = await res.json();
        if (displayName) displayName.value = data.display_name || "";
        if (email) email.value = data.email || "";
      } catch {
        show("error", "Network error while loading profile.");
      }
    })();

    if (!form) return;
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      hide();

      const dn = (displayName?.value || "").trim();
      const em = (email?.value || "").trim();
      const pw = password?.value || "";

      if (!dn || !em) {
        show("error", "Display name and email are required.");
        return;
      }

      btn && (btn.disabled = true);
      btn && (btn.textContent = "Saving…");

      try {
        const res = await apiFetch("/api/me", {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ email: em, displayName: dn, password: pw }),
        });

        if (res.status === 401) {
          clearToken();
          toLogin("invalid_token");
          return;
        }

        if (!res.ok) {
          const msg = await res.text();
          show("error", msg || "Update failed.");
          return;
        }

        const json = await res.json();
        const token = json?.token || "";
        if (token) {
          setToken(token); // Update token if email changed
          syncAuthUI(); // Update UI
        }

        show("success", "Profile updated successfully.");
        if (password) password.value = ""; // Clear password field
      } catch {
        show("error", "Network error while updating profile.");
      } finally {
        btn && (btn.disabled = false);
        btn && (btn.textContent = "Save changes");
      }
    });
  };

  const initVersionDashboard = async () => {
    if (!location.pathname.startsWith("/versions/")) return;
    const versionEl = document.querySelector("[data-version]");
    if (!versionEl) return;
    
    const version = versionEl.dataset.version;
    const [topSkillsEl, topProficiencyEl, profDistEl] = [
      "dashTopSkills",
      "dashTopProficiency",
      "dashProfDist",
    ].map((id) => document.getElementById(id));

    const escapeHtml = (s) =>
      String(s ?? "").replace(/[&<>"']/g, (c) => {
        switch (c) {
          case "&": return "&amp;";
          case "<": return "&lt;";
          case ">": return "&gt;";
          case '"': return "&quot;";
          case "'": return "&#39;";
          default: return c;
        }
      });

    const renderTopSkills = (rows) => {
      if (!topSkillsEl) return;
      if (!rows?.length) {
        topSkillsEl.innerHTML =
          '<tr><td class="px-4 py-4 text-stone-500" colspan="2">No data.</td></tr>';
        return;
      }
      const loggedIn = Boolean(getToken());
      topSkillsEl.innerHTML = rows
        .map(
          (r) => {
            const skillName = escapeHtml(r.skillName);
            const skillLink = loggedIn
              ? `<a href="/skills/${escapeHtml(r.skillId)}" class="text-brand-600 hover:text-brand-700 hover:underline">${skillName}</a>`
              : skillName;
            return `
              <tr class="hover:bg-stone-50/60">
                <td class="px-4 py-3 font-medium text-stone-900">${skillLink}</td>
                <td class="px-4 py-3 text-stone-600 font-mono text-xs">${Number(
                  r.userCount ?? 0,
                )}</td>
              </tr>
            `;
          }
        )
        .join("");
    };

    const renderTopProficiency = (rows) => {
      if (!topProficiencyEl) return;
      if (!rows?.length) {
        topProficiencyEl.innerHTML =
          '<tr><td class="px-4 py-4 text-stone-500" colspan="2">No data.</td></tr>';
        return;
      }
      const loggedIn = Boolean(getToken());
      topProficiencyEl.innerHTML = rows
        .map(
          (r) => {
            const skillName = escapeHtml(r.skillName);
            const skillLink = loggedIn
              ? `<a href="/skills/${escapeHtml(r.skillId)}" class="text-brand-600 hover:text-brand-700 hover:underline">${skillName}</a>`
              : skillName;
            return `
              <tr class="hover:bg-stone-50/60">
                <td class="px-4 py-3 font-medium text-stone-900">${skillLink}</td>
                <td class="px-4 py-3 text-stone-600 font-mono text-xs">${Number(
                  r.avgProficiency ?? 0,
                ).toFixed(1)}</td>
              </tr>
            `;
          }
        )
        .join("");
    };

    const renderProfDist = (dist) => {
      if (!profDistEl) return;
      const values = [1, 2, 3, 4, 5].map((k) => Number(dist?.[String(k)] ?? 0));
      const max = Math.max(1, ...values);

      profDistEl.innerHTML = [1, 2, 3, 4, 5]
        .map((k, i) => {
          const count = values[i];
          const pct = max > 0 ? (count / max) * 100 : 0;
          return `
          <div class="flex items-center gap-3">
            <div class="w-4 text-xs font-mono text-stone-400 text-right">${k}</div>
            <div class="flex-1 h-2 bg-stone-100 rounded-sm overflow-hidden">
              <div class="h-full bg-brand-500 transition-all duration-500" style="width: ${pct}%"></div>
            </div>
            <div class="w-8 text-xs font-mono text-stone-500 text-right">${count}</div>
          </div>
        `;
        })
        .join("");
    };

    try {
      const res = await fetch(`/api/dashboard/${version}`);
      if (!res.ok) throw new Error("Failed to load version data");
      const data = await res.json();
      
      renderTopSkills(data.top_skills);
      renderTopProficiency(data.top_proficiency);
      renderProfDist(data.prof_dist);
    } catch (err) {
      console.error(err);
      if (topSkillsEl)
        topSkillsEl.innerHTML =
          '<tr><td class="px-4 py-4 text-red-500" colspan="2">Failed to load</td></tr>';
      if (topProficiencyEl)
        topProficiencyEl.innerHTML =
          '<tr><td class="px-4 py-4 text-red-500" colspan="2">Failed to load</td></tr>';
      if (profDistEl)
        profDistEl.innerHTML = '<div class="text-sm text-red-500">Failed to load</div>';
    }
  };

  // Logout: clear localStorage token on submit.
  const initLogout = () => {
    document.addEventListener("submit", (e) => {
      const form = e.target;
      if (!(form instanceof HTMLFormElement)) return;
      if (form.getAttribute("action") !== "/logout") return;
      clearToken();
    });
  };

  initLogout();
  initLogin();
  initSignup();
  initProfile();
  initHomeDashboard();
  initVersionDashboard();
  initSkillsUpsert();
  syncAuthUI();
  guard();
})();

