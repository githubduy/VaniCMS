@core @theme
Feature: Themes (journey 01:30)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Plugin pages are wrapped in the chosen theme
    Then GET "/shop" returns 200 containing "/theme/market/theme.css"
    And GET "/shop" returns 200 containing "<nav"

  Scenario: The home page of a web shop shows the shop
    Given the shop has the product "T-shirt" priced "199000" with sizes "S" and stock 1
    Then GET "/" returns 200 containing "T-shirt"

  Scenario: Switching theme keeps content and customisation
    Given the shop has the product "T-shirt" priced "199000" with sizes "S" and stock 1
    When the owner sets the accent colour to "#c2185b"
    And the owner switches to the theme "minimal"
    Then GET "/shop" returns 200 containing "/theme/minimal/theme.css"
    And GET "/shop" returns 200 containing "--accent: #c2185b"
    And GET "/shop" returns 200 containing "T-shirt"

  Scenario: Invalid accent colours are refused
    When the owner sets the accent colour to "red;}</style><script>"
    Then the response status is 422

  Scenario: A theme in the data folder overrides the built-in one
    Given the data folder has a theme "market" whose CSS contains "/* custom market */"
    Then GET "/theme/market/theme.css" returns 200 containing "/* custom market */"
