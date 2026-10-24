@journey
Feature: Webshop in 4 minutes 20 seconds (acceptance journey, HTTP version)
  The browser version of this journey (Playwright, 375 px and 1366 px) comes next; this one checks every server step.

  Scenario: A first-time owner publishes a working webshop
    Given an empty data folder
    And the journey clock starts
    When VaniCMS starts with the shop plugin
    Then GET "/setup" returns 200 containing "Create your admin account"
    When I create the admin "Test Owner" "owner@example.com" with password "correct horse 42"
    And I choose the site type "webshop"
    And I choose the theme "market"
    And I upload a 4000x3000 photo of about 8 MB
    And I add the product "T-shirt" priced "199000" in category "Clothes" with option "Size" values "S, M, L" and the uploaded photo
    And the owner configures the store named "Test shop" in country "VN" with cash on delivery
    And the owner publishes the store
    Then a visitor sees "/shop" with status 200 containing "T-shirt"
    When a visitor adds 1 of "T-shirt" size "M" to the cart
    And the visitor checks out as "Minh" phone "0905123456" address "Hue" paying "cod"
    Then the visitor sees the order page containing "Cash on delivery"
    And the owner sees 1 new order in the admin
    And the whole journey took less than 260 seconds
