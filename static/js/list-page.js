// Shared by the task, dataset and machine lists.
(() => {
    const form = document.querySelector('.task-list-filters');
    const listing = document.querySelector('[data-list]');
    const error = document.querySelector('.task-list-error');
    window.addEventListener('pageshow', (event) => {
        if (event.persisted) form.reset();
    });
    // Row actions such as Remove also send requests from inside the listing.
    listing.addEventListener('htmx:beforeRequest', (event) => {
        if (event.detail.elt === listing) error.hidden = true;
    });
    listing.addEventListener('htmx:afterRequest', (event) => {
        if (event.detail.elt === listing) error.hidden = event.detail.successful;
    });
})();
