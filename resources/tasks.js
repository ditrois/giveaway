(() => {
  const main = document.getElementById("main");
  const feedback = document.getElementById("task-update-feedback");
  if (!main || !feedback || !window.fetch || !window.SubmitEvent) return;

  let busy = false;
  main.addEventListener("submit", async (event) => {
    const form = event.target;
    const button = event.submitter;
    if (!form.matches("form[data-task-state]") || !button) return;
    event.preventDefault();
    if (busy) return;

    const current = document.getElementById("task-results");
    const card = form.closest("[data-task]");
    const accountID = form.elements.account_id?.value || "";
    const pending = button.value === "pending";
    const body = new URLSearchParams(new FormData(form));
    body.set(button.name, button.value);
    busy = true;
    button.disabled = true;
    current.setAttribute("aria-busy", "true");
    feedback.classList.remove("alert");
    feedback.textContent = "Menyimpan perubahan…";
    feedback.hidden = false;

    try {
      const response = await fetch(form.action, {
        method: "POST",
        headers: { "X-Task-Results": "1" },
        body,
      });
      if (response.redirected || response.status === 401 || response.status === 419) throw new Error("session");
      if (!response.ok && response.status !== 409) throw new Error("save");
      const doc = new DOMParser().parseFromString(await response.text(), "text/html");
      const updated = doc.getElementById("task-results");
      if (!updated) throw new Error("result");

      const cards = [...updated.querySelectorAll("[data-task]")];
      for (const details of current.querySelectorAll("[data-task] details[open]")) {
        const original = details.closest("[data-task]");
        const other = cards.find((item) => item.dataset.task === original.dataset.task);
        const index = [...original.querySelectorAll("details")].indexOf(details);
        const matching = other?.querySelectorAll("details")[index];
        if (matching) matching.open = true;
      }
      const stillFocused = document.activeElement === button || document.activeElement === document.body;
      const originalSection = card.closest("section");
      const nextIDs = [...originalSection.querySelectorAll("[data-task]")].map((item) => item.dataset.task);
      const nextIndex = nextIDs.indexOf(card.dataset.task);
      const section = updated.querySelector(`[aria-labelledby="${originalSection.getAttribute("aria-labelledby")}"]`);
      const same = [...(section?.querySelectorAll("[data-task]") || [])].find((item) => item.dataset.task === card.dataset.task);
      const replacement = same && [...same.querySelectorAll("form[data-task-state]")].find((item) => (item.elements.account_id?.value || "") === accountID);
      const neighbor = section?.querySelectorAll("[data-task]")[nextIndex]?.querySelector("h4 a");

      current.replaceWith(updated);
      const newURL = new URL(updated.dataset.url, window.location.href);
      if (newURL.pathname === window.location.pathname && newURL.search !== window.location.search) {
        history.replaceState(history.state, "", newURL);
      }
      feedback.textContent = response.ok
        ? (pending ? "Tugas dikembalikan ke daftar belum selesai." : "Penyelesaian tugas disimpan.")
        : "Tugas sudah berubah. Daftar telah diperbarui.";
      if (stillFocused) {
        const target = replacement?.querySelector("button") || neighbor || section?.querySelector("h2") || feedback;
        if (!target.matches("button, a")) target.tabIndex = -1;
        target.focus({ preventScroll: true });
      }
    } catch (error) {
      feedback.classList.add("alert");
      feedback.textContent = error.message === "session"
        ? "Sesi telah berakhir. Masuk kembali untuk melanjutkan."
        : "Perubahan belum dapat dikonfirmasi. Coba lagi untuk memperbarui daftar.";
    } finally {
      button.disabled = false;
      current.removeAttribute("aria-busy");
      busy = false;
    }
  });
})();
