const form = document.getElementById("contact-form");
const status = document.getElementById("contact-status");
const button = form.querySelector("button");

form.hidden = false;
form.addEventListener("submit", async (event) => {
  event.preventDefault();
  if (button.disabled) return;
  button.disabled = true;
  status.dataset.state = "";
  status.textContent = "Sending…";
  try {
    const response = await fetch(form.action, {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify(Object.fromEntries(new FormData(form))),
      signal: AbortSignal.timeout(20000),
    });
    if (response.status === 429) throw new Error("Too many messages. Wait a minute and try again.");
    if (response.status === 400) throw new Error("Check your email address and message, then try again.");
    if (!response.ok) throw new Error("");
    form.reset();
    status.dataset.state = "sent";
    status.textContent = "Message sent. You will get the answer by email.";
  } catch (error) {
    status.dataset.state = "failed";
    status.textContent = error instanceof Error && /^(Too|Check)/.test(error.message) ? error.message : "Message not sent. Your text is still here: try again later.";
  } finally {
    button.disabled = false;
  }
});
