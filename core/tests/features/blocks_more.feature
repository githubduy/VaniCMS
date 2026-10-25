@core @blocks @more
Feature: Blocks: two columns and filtered HTML

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: A two-column block puts two texts side by side
    Given the owner saves the page "Two columns" as "published" with the blocks:
      | type    | left       | right       |
      | columns | Left words | Right words |
    Then a visitor sees "/two-columns" with status 200 containing "Left words"
    And a visitor sees "/two-columns" with status 200 containing "Right words"
    And GET "/two-columns.md" returns 200 containing "Right words"

  Scenario: A filtered HTML block keeps safe tags and drops scripts and script links
    Given the owner saves the page "Notes" as "published" with the blocks:
      | type | html |
      | html | <p>Hello <strong>friend</strong></p><script>alert(1)</script><a href="javascript:alert(2)">bad link</a><a href="https://example.com/a">good link</a> |
    Then a visitor sees "/notes" with status 200 containing "<strong>friend</strong>"
    And a visitor sees "/notes" with status 200 containing "https://example.com/a"
    And a visitor does not see "alert(1)" on "/notes"
    And a visitor does not see "javascript:" on "/notes"
    And GET "/notes.md" returns 200 containing "Hello friend"
