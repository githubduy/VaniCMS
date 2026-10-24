@core @settings
Feature: General settings: time zone, and date and number styles per language

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "T-shirt" priced "199000" with sizes "S, M" and stock 5
    And the store is published

  Scenario: The owner opens the general settings page
    Then GET "/admin/settings" returns 200 containing "Time zone"

  Scenario: An editor cannot open the general settings
    When the owner adds the user "Lan Editor" with email "editor@example.com" and role "editor" and password "editor pass 42"
    And the editor logs in with "editor@example.com" and "editor pass 42"
    Then the editor opens "/admin/settings" and gets 403

  Scenario: The owner saves the time zone and the styles
    When the owner saves the general settings:
      | field         | value            |
      | timezone      | Asia/Ho_Chi_Minh |
      | date_style.en | ymd              |
    Then I am redirected to "/admin/settings?saved=1"
    And GET "/admin/settings?saved=1" returns 200 containing "Saved."

  Scenario: An unknown time zone is refused
    When the owner saves the general settings:
      | field    | value     |
      | timezone | Mars/Base |
    Then the response status is 422
    And the page contains "Choose a time zone"

  Scenario: An unknown date style is refused
    When the owner saves the general settings:
      | field         | value   |
      | date_style.en | yyyy/xx |
    Then the response status is 422
    And the page contains "Choose a date style"

  Scenario: Orders show the time in the site time zone and the chosen date style
    Given a visitor adds 2 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "12 Le Duan, Da Nang" paying "cod"
    And every order was placed at "2026-10-25 10:00:00" UTC
    When the owner saves the general settings:
      | field         | value            |
      | timezone      | Asia/Ho_Chi_Minh |
      | date_style.en | ymd              |
    Then GET "/admin/shop/orders" returns 200 containing "2026-10-25 17:00"

  Scenario: Vietnamese visitors see dates and prices in the Vietnamese styles by default
    Given a visitor adds 1 of "T-shirt" size "S" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    And every order was placed at "2026-10-25 10:00:00" UTC
    When the owner sets the site language to "vi"
    Then GET "/admin/shop/orders" returns 200 containing "25/10/2026 10:00"
    And GET "/shop" returns 200 containing "199.000 ₫"

  Scenario: The owner changes the number style of Vietnamese
    Given the owner sets the site language to "vi"
    When the owner saves the general settings:
      | field           | value     |
      | number_style.vi | comma-dot |
    Then GET "/shop" returns 200 containing "199,000 ₫"
