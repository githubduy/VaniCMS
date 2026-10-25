@core @pages @manage
Feature: Pages: preview of the saved page, deleting a page, and moving blocks

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner previews a draft that visitors cannot see
    Given the owner saves the page "Secret plan" as "draft" with the blocks:
      | type      | level | text               | items | ordered | label | url |
      | paragraph |       | Only for the team. |       |         |       |     |
    When the owner previews the page "Secret plan"
    Then the response status is 200
    And the page contains "Preview: this is the saved page"
    And the page contains "Only for the team."
    And a visitor sees "/secret-plan" with status 404 containing "Page not found"

  Scenario: A visitor cannot open the preview
    Given the owner saves the page "Secret plan" as "draft" with the blocks:
      | type      | level | text    | items | ordered | label | url |
      | paragraph |       | Hidden. |       |         |       |     |
    When a visitor opens the preview of the page "Secret plan"
    Then I am redirected to "/login"

  Scenario: Deleting a page also removes its menu link
    Given the owner saves the page "Our story" as "published" with the blocks:
      | type      | level | text          | items | ordered | label | url |
      | paragraph |       | We sell rice. |       |         |       |     |
    And the owner adds the menu item "Story" to the "header" menu linking to the page "Our story"
    Then a visitor sees the menu link "Story" to "/our-story" on "/"
    When the owner deletes the page "Our story"
    Then a visitor sees "/our-story" with status 404 containing "Page not found"
    And a visitor does not see the menu link "Story" on "/"
    And GET "/admin/pages?deleted=1" returns 200 containing "The page was deleted."
    And GET "/admin/pages" returns 200 not containing "Our story"

  Scenario: The delete button asks first
    Given the owner saves the page "Our story" as "published" with the blocks:
      | type      | level | text          | items | ordered | label | url |
      | paragraph |       | We sell rice. |       |         |       |     |
    When the owner opens the delete question of the page "Our story"
    Then the response status is 200
    And the page contains "Delete the page"

  Scenario: The page editor marks its blocks so they can be moved by their handles
    Given the owner saves the page "Our story" as "published" with the blocks:
      | type      | level | text  | items | ordered | label | url |
      | paragraph |       | One.  |       |         |       |     |
      | paragraph |       | Two.  |       |         |       |     |
    When the owner opens the editor of the page "Our story"
    Then the editor shows "data-blocks-form"
    And the editor shows "page-editor.js"
