describe('Results atlas', () => {
    beforeEach(() => {
        cy.visit('/login');
        cy.visit('/training-tasks?name=Fixture+gallery');
    });

    for (const total of [180, 738]) {
        it(`bounds thumbnails, originals and markup for ${total} plots`, () => {
            cy.intercept({ method: 'GET', pathname: '/data/**', query: { thumbnail: '1' } }).as('thumb');
            cy.intercept('GET', '/data/*.png').as('original');
            cy.contains('a', `Fixture gallery ${total}`).click();
            cy.contains('#plots [role=status]', `1–6 of ${total}`);
            cy.get('.plot-card').should('have.length', 6);
            cy.get('@original.all').should('have.length', 0);
            cy.get('.plot-card img').first().should(([img]) => {
                expect(img.naturalWidth).to.equal(256);
            });
            cy.get('@thumb.all').its('length').should('be.within', 1, 6);
            cy.document().then(doc => expect(doc.querySelectorAll('*').length).to.be.lessThan(450));
            cy.location('href').then(url => cy.request(url).its('body.length').should('be.lessThan', 45000));
            cy.get('.plot-card').first().invoke('attr', 'href').as('firstPlot', { type: 'static' });
            cy.get('.plot-card').first().click();
            cy.wait('@original');
            cy.contains('.plot-viewer button', 'Next plot').click();
            cy.wait('@original');
            cy.get('.plot-viewer img[src]').should('have.length', 1);
            cy.get('.plot-viewer').trigger('keydown', { key: 'ArrowLeft' });
            cy.get('@firstPlot').then(path => cy.get('.plot-viewer img').should('have.attr', 'src').and('include', path));
            cy.contains('.plot-viewer button', 'Close').click();
            cy.get('.plot-card').first().should('be.focused');
            cy.get('.plot-viewer img').should('not.have.attr', 'src');
            cy.contains('[aria-label="Plot pages"] a', 'Next').click();
            cy.contains('#plots [role=status]', `7–12 of ${total}`);
            cy.get('.plot-card').should('have.length', 6);
            cy.get('@firstPlot').then(path => cy.get('.plot-card').first().should('not.have.attr', 'href', path));
        });
    }

    it('filters legacy names across pages and keeps result actions available', () => {
        cy.contains('a', 'Fixture gallery 180').click();
        cy.get('select[name=category] option').should('have.length', 2);
        cy.get('[name=q]').type('ANTIPROTON_split.train');
        cy.contains('button', 'Apply').click();
        cy.contains('#plots [role=status]', '1–5 of 5 plots');
        cy.get('.plot-card').should('have.length', 5).each(card => {
            expect(card.text()).to.include('antiproton_Split.TRAIN');
            expect(card.find('span')).to.have.length(0);
        });
        cy.get('[name=q]').clear().type('%');
        cy.contains('button', 'Apply').click();
        cy.contains('No plots match these filters.');
        cy.contains('Clear filters').click();
        cy.location('pathname').then(path => {
            cy.request({ url: path, qs: { category: 'Purity' } }).its('body').should('include', 'No plots match');
        });
        cy.get('select[name=category]').select('Validation curves');
        cy.contains('button', 'Apply').click();
        cy.get('.plot-card').should('have.length', 1).and('contain.text', 'p_purity_optimized_threshold.png');
        cy.contains('.task-detail-metadata a', 'Mixed periods 2023').should('have.attr', 'href', '/training-datasets/1');
        cy.get('.atlas-main .atlas-details').should('contain.text', 'Training dataset');
        cy.get('.atlas-logs > .atlas-log-steps > li').should('have.length', 2).first().should('contain.text', 'Training').and('contain.text', 'dataset_out.log');
        cy.get('.atlas-logs > .atlas-log-steps > li').last().should('contain.text', 'Benchmarking');
        cy.get('.atlas-logs > .atlas-log-steps a[target=_blank][href="/data/pdi_plots_out.log"]').should('be.visible');
        cy.get('.atlas-logs details.atlas-log-run').should('not.have.attr', 'open');
        cy.get('.atlas-logs details.atlas-log-run').should('contain.text', 'Earlier run')
            .find('a[href="/data/run1-pdi_train_err.log"]').should('have.length', 2);
        cy.get('.atlas-models .atlas-file-list li').should('have.length', 6);
        cy.get('.atlas-models a[download][href="/data/pion.onnx"]').should('have.attr', 'aria-label', 'Download pion.onnx');
        cy.get('.atlas-sidebar a[download]').each(link => cy.request(link.attr('href')).its('status').should('eq', 200));
        cy.get('.plot-card img').first().should('have.attr', 'srcset').and('include', 'thumbnail=2 2x');
        cy.get('#copy-task-config').should('be.enabled');
        cy.contains('a', 'Reuse in new task').should('have.attr', 'href').and('include', 'fromTask=');
        cy.intercept('POST', '**/upload-to-ccdb', { statusCode: 200 }).as('upload');
        cy.window().then(win => {
            const confirm = cy.stub(win, 'confirm').as('confirm');
            confirm.onFirstCall().returns(false);
            confirm.onSecondCall().returns(true);
        });
        cy.contains('button', 'Upload to CCDB').click();
        cy.get('@upload.all').should('have.length', 0);
        cy.get('@confirm').should('have.been.calledOnceWithExactly', 'Are you sure you want to upload Fixture gallery 180?');
        cy.contains('button', 'Upload to CCDB').click();
        cy.wait('@upload');
    });

    it('requires sign-in to revalidate a cached preview', () => {
        cy.contains('a', 'Fixture gallery 180').click();
        cy.get('.plot-card img').first().invoke('attr', 'src').then(url => {
            cy.request(url).then(response => {
                expect(response.headers['cache-control']).to.equal('private, no-cache');
                const headers = { 'If-None-Match': response.headers.etag };
                cy.request({ url, headers }).its('status').should('eq', 304);
                cy.clearCookies();
                cy.request({ url, headers, failOnStatusCode: false }).its('status').should('eq', 401);
            });
        });
    });
});
