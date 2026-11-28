/// <reference types="cypress" />

describe('Training Dataset Management', () => {
    beforeEach(() => {
        cy.visit('/login');
    });

    const generateUniqueName = (prefix) => {
        const uuid = Cypress._.random(0, 1e6);
        return `${prefix}_${uuid}`;
    };

    const selectFiles = () => {
        cy.contains('#file-tree button', 'Small fixture run').click();
        cy.get('#tree-current-path').should('have.text', '/alice/sim/2024/LHC24f3/0/523397');
        cy.get('#switch-to-find-button').click();

        const rows = '#find-panel:visible [id="file-list"] li';
        cy.get(rows).should('have.length', 8);
        for (let i = 0; i < 5; i++) {
            cy.get(rows).first().click();
        }
        cy.get('#selected-files li').should('have.length', 5);
    };

    it('creates and removes a dataset', () => {
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        const testName = generateUniqueName('LHC24f3');
        cy.get('#train-dataset-name').type(testName);

        selectFiles();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        const datasetEntry = cy.contains('#training-datasets-listing a', testName).closest('[data-dataset-row]')
        datasetEntry.should('exist')
        datasetEntry.within(() => cy.get('button').contains('Remove').click())

        cy.get('[data-dataset-row]').should('have.length', 25).and('not.contain.text', testName)
    });

    it('applies list filters in SQL and restores the view through navigation', () => {
        const rows = '[data-dataset-row]';
        cy.intercept('GET', '/training-datasets/list?*').as('datasets');
        cy.get('input[name="name"]').type('Paging dataset fixture');
        cy.get('input[name="from"]').type('20/11/2024');
        cy.get('input[name="to"]').type('21/11/2024');
        cy.get('select[name="sort"]').select('oldest');
        cy.contains('button', 'Apply').click();

        cy.wait('@datasets').its('response.body').should(body => {
            expect(body.length).to.be.lessThan(40000);
        });
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0001');
        cy.get(rows).first().find('button').should('not.exist');
        cy.get(rows).eq(1).find('button').should('have.text', 'Remove');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.location('search').should('contain', 'page=2');
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0026');

        cy.reload();
        cy.get('input[name="from"]').should('have.value', '20/11/2024');
        cy.get('input[name="to"]').should('have.value', '21/11/2024');
        cy.get(rows).first().should('contain.text', '0026');
        cy.go('back');
        cy.get(rows).first().should('contain.text', '0001');
        cy.go('forward');
        cy.get(rows).first().should('contain.text', '0026');

        cy.intercept('GET', '/training-datasets/filter-choices/owner?*').as('owners');
        cy.get('#dataset-owner-value').click();
        cy.get('#dataset-owner-search').type('nbohr');
        cy.wait('@owners').its('response.body').should('have.length', 1);
        cy.contains('#dataset-owner-choices button', 'Niels Bohr').click();
        cy.get('input[name="period"]').type('lhc24f3');
        cy.get('input[name="run"]').type('523397');
        cy.contains('button', 'Apply').click();
        cy.location('search').should('contain', 'owner=2').and('not.contain', 'page=');
        cy.get(rows).should('have.length', 25).first().should('contain.text', '0001');
        cy.get(rows).find('button').should('not.exist');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.get(rows).first().should('contain.text', '0051');
        cy.reload();
        cy.get('#dataset-owner-value').should('have.text', 'Niels Bohr (nbohr)');
        cy.get('input[name="period"]').should('have.value', 'lhc24f3');
        cy.get('input[name="run"]').should('have.value', '523397');
        cy.go('back');
        cy.get(rows).first().should('contain.text', '0001');
        cy.go('forward');
        cy.get(rows).first().should('contain.text', '0051');
    });

    it('matches the period and run within the same dataset file', () => {
        cy.visit('/training-datasets?name=Run+paging+fixture&period=lhc25h4&run=523397');
        cy.contains('No training datasets to show.').should('be.visible');
        cy.get('input[name="run"]').clear().type('600000');
        cy.contains('button', 'Apply').click();
        cy.get('[data-dataset-row]').should('have.length', 1).and('contain.text', 'Run paging fixture').and('contain.text', 'LHC25h4');
    });

    it('pages the run summaries of another user’s dataset and keeps whole-period totals', () => {
        cy.visit('/training-datasets?name=Run+paging+fixture');
        cy.get('[data-dataset-row]').should('have.length', 1).and('contain.text', '+2 more');
        cy.get('[data-dataset-row]').should('contain.text', '13355 files');
        cy.contains('[data-dataset-row] a', 'Run paging fixture').click();

        cy.get('#dataset-content').should('contain.text', 'LHC24f3').and('contain.text', '10581 files');
        cy.get('[data-aod-run]').should('have.length', 50).first().should('contain.text', 'Run 523397');
        cy.contains('a[rel="next"]', 'Next').click();
        cy.location('search').should('eq', '?page=2');
        cy.get('[data-aod-run]').should('have.length', 50).first().should('contain.text', 'Run 523447');
        cy.get('#dataset-content').should('contain.text', '10581 files');
        cy.reload();
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523447');
        cy.go('back');
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523397');
        cy.go('forward');
        cy.get('[data-aod-run]').first().should('contain.text', 'Run 523447');
        cy.location('pathname').then(path => {
            cy.request(path + '?page=2').its('body').should(body => {
                expect(body.length).to.be.lessThan(55000);
                expect(body).not.to.contain('AO2D.root');
            });
            cy.visit(path + '?page=99');
        });
        cy.contains('No runs on this page.').should('be.visible');
        cy.contains('a', 'First page').click();
        cy.get('[data-aod-run]').should('have.length', 50);
    });

    it('disallows submission without a name', () => {
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        cy.get('#train-dataset-name').should(($input) => {
            expect($input[0].checkValidity()).to.be.false;
            expect($input[0].validationMessage).to.contain('Please fill out this field.');
        });
    });

    it('validation error for duplicated name', () => {
        cy.get('[data-dataset-row] a').first().invoke('text').then(name => {
            let alreadyExisting = name
            cy.wrap(alreadyExisting.trim()).as('alreadyExisting')
        })
        cy.get('main a')
            .contains('Create Training Dataset')
            .click();

        cy.get('@alreadyExisting').then(alreadyExisting => {
            cy.get('#train-dataset-name').type(alreadyExisting);
        })

        selectFiles();

        cy.get('#submit-dataset-form button[type="submit"]')
            .contains('Submit')
            .click();

        cy.get('#errors').should('contain.text', 'Name must be unique')
    });
});
