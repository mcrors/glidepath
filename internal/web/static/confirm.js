// Shows the question of hx-confirm in the #confirm-dialog modal, in place
// of the confirm() box of the browser. A button can set the label of the
// action button with data-confirm-button, and make it red with
// data-confirm-danger.
document.addEventListener("htmx:confirm", function (evt) {
  if (!evt.detail.question) {
    return; // the element has no hx-confirm
  }
  var dialog = document.getElementById("confirm-dialog");
  if (!dialog) {
    return; // no dialog on the page: htmx uses confirm()
  }
  evt.preventDefault();

  var elt = evt.detail.elt;
  var ok = dialog.querySelector("[data-confirm-ok]");
  dialog.querySelector("[data-confirm-question]").textContent = evt.detail.question;
  ok.textContent = elt.getAttribute("data-confirm-button") || "Continue";
  ok.classList.toggle("btn-error", elt.hasAttribute("data-confirm-danger"));
  ok.classList.toggle("btn-primary", !elt.hasAttribute("data-confirm-danger"));

  ok.onclick = function () {
    dialog.close();
    evt.detail.issueRequest(true); // true: do not ask again
  };
  dialog.showModal();
  ok.focus();
});
