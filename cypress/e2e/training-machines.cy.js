/// <reference types="cypress" />

describe('Training Machine Management', () => {
    beforeEach(() => {
        cy.visit('/login');
        cy.visit('/training-machines');
    });

    const generateUniqueName = (prefix) => {
        const uuid = Cypress._.random(0, 1e6);
        return `${prefix}_${uuid}`;
    };

    it('shows credentials once, opens the machine details and removes the machine', () => {
        cy.get('main a')
            .contains('Register Training Machine')
            .click();

        const testName = generateUniqueName('tm');
        cy.get('input[name="name"]').type(testName);
        cy.get('button[type="submit"]').click();
        cy.get('input[name="id"]').should('have.attr', 'readonly');
        cy.get('input[name="id"]').invoke('val').should('match', /^\d+$/);
        cy.get('input[name="secretKey"]').should('have.attr', 'readonly');
        cy.get('input[name="secretKey"]').invoke('val').should('not.be.empty');
        cy.get('#done-button').click();

        cy.contains('a.task-name', testName).click();
        cy.contains('h1', testName).should('be.visible');
        cy.contains('dd', 'Never Active').should('be.visible');
        cy.get('input[name="secretKey"]').should('not.exist');
        cy.visit('/training-machines');

        let tmObject = cy.contains('tr', testName) 
        tmObject.should('exist')
        tmObject.within(() => cy.get('button').contains('Remove').click())
        cy.contains('tr', testName).should('not.exist')
    });

    it('combines name, owner and sort and restores the applied filters', () => {
        cy.get('input[name="name"]').type('TM');
        cy.get('select[name="sort"]').select('name-desc');
        cy.contains('button', 'Apply').click();
        cy.get('.task-name').first().should('have.text', 'tm2');
        cy.get('.task-name').last().should('have.text', 'tm1');

        cy.intercept('GET', '/training-machines/filter-choices/owner?*').as('owners');
        cy.get('#machine-owner-value').click();
        cy.get('#machine-owner-search').type('nbohr');
        cy.wait('@owners').its('response.body').should('have.length', 1);
        cy.contains('#machine-owner-choices button', 'Niels Bohr').click();
        cy.contains('button', 'Apply').click();
        cy.location('search').should('contain', 'owner=2').and('contain', 'sort=name-desc');
        cy.get('.task-name').should('have.length', 1).and('have.text', 'tm2');
        cy.contains('tr', 'Niels Bohr').find('button').should('not.exist');
        cy.reload();
        cy.get('#machine-owner-value').should('have.text', 'Niels Bohr (nbohr)');
        cy.get('input[name="name"]').should('have.value', 'TM').clear().type('%');
        cy.contains('button', 'Apply').click();
        cy.contains('No training machines to show.').should('be.visible');
        cy.contains('a', 'Clear').click();
        cy.get('select[name="sort"]').should('have.value', 'activity');
        cy.get('.task-name').should('have.length', 2);
    });

    it('disallows submission without a name', () => {
        cy.get('main a')
            .contains('Register Training Machine')
            .click();

        cy.get('button[type="submit"]')
            .click();

        cy.get('input[name="name"]').should(($input) => {
            expect($input[0].checkValidity()).to.be.false;
            expect($input[0].validationMessage).to.contain('Please fill out this field.');
        });
    });

    it('validation error for duplicated name', () => {
        cy.get('tbody tr').first().children().first().invoke('text').then(name => {
            let alreadyExisting = name
            cy.wrap(alreadyExisting.trim()).as('alreadyExisting')
        })

        cy.get('main a')
            .contains('Register Training Machine')
            .click();

        cy.get('@alreadyExisting').then(alreadyExisting => {
            cy.get('input[name="name"]').type(alreadyExisting);
        })
        cy.get('button[type="submit"]').click();

        cy.get('#errors').should('contain.text', 'Name must be unique')
    });
});
