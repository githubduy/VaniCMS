@core @hooks
Feature: Hooks: filters change what visitors see, actions are delivered again, slow filters are skipped

  Background:
    Given an empty data folder
    And VaniCMS starts with the sample plugins
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: A filter of a plugin changes the title a visitor sees
    Given the owner saves the page "Hello" as "published" with the blocks:
      | type      | level | text     | items | ordered | label | url |
      | paragraph |       | Welcome. |       |         |       |     |
    When a visitor opens "/hello"
    Then the page contains "[F] Hello"

  Scenario: A filter of a plugin changes the title the owner previews
    Given the owner saves the page "Secret" as "draft" with the blocks:
      | type      | level | text | items | ordered | label | url |
      | paragraph |       | Shh. |       |         |       |     |
    When the owner previews the page "Secret"
    Then the page contains "[F] Secret"

  Scenario: A slow filter is skipped, so the visitor gets the page in time
    Given the owner saves the page "Slow" as "published" with the blocks:
      | type      | level | text      | items | ordered | label | url |
      | paragraph |       | Patience. |       |         |       |     |
    When a visitor opens "/slow" within 1000 milliseconds
    Then the page contains "Patience."

  Scenario: A failed action is delivered again
    Given the owner saves the page "Notes" as "published" with the blocks:
      | type      | level | text       | items | ordered | label | url |
      | paragraph |       | Try again. |       |         |       |     |
    Then within 5 seconds the hook plugin has received 1 saved pages

  Scenario: A plugin event reaches the core even when its first tries fail
    Given the core counts the event "hooktest.ping"
    When a visitor opens "/hooktest/event"
    Then the response status is 200
    And within 5 seconds the core has received 1 events

  Scenario: A plugin event sent twice with one key is handled once
    Given the core counts the event "hooktest.ping"
    When a visitor opens "/hooktest/event-once"
    Then the response status is 200
    And within 5 seconds the core has received 1 events
    And the core has still received 1 events
