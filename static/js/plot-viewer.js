(() => {
    const cards = Array.from(document.querySelectorAll('.plot-card'));
    const dialog = document.querySelector('.plot-viewer');
    const image = dialog.querySelector('img');
    const steps = dialog.querySelectorAll('[data-step]');
    let index = 0;

    function show(position) {
        const card = cards[position];
        if (!card) return;
        index = position;
        const title = card.querySelector('strong').textContent;
        dialog.querySelector('h2').textContent = title;
        image.alt = title;
        image.src = card.href;
        dialog.querySelector('a').href = card.href;
        steps[0].disabled = position === 0;
        steps[1].disabled = position === cards.length - 1;
    }

    cards.forEach((card, position) => card.addEventListener('click', event => {
        if (event.ctrlKey || event.metaKey || event.shiftKey || event.altKey) return;
        event.preventDefault();
        show(position);
        dialog.showModal();
    }));
    dialog.querySelector('header button').addEventListener('click', () => dialog.close());
    dialog.addEventListener('close', () => image.removeAttribute('src'));
    steps.forEach(button => button.addEventListener('click', () => show(index + Number(button.dataset.step))));
    dialog.addEventListener('keydown', event => {
        if (event.key === 'ArrowLeft') show(index - 1);
        if (event.key === 'ArrowRight') show(index + 1);
    });
})();
