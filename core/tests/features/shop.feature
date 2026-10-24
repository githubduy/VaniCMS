@shop
Feature: Products with variants (journey 02:00 → 03:00)

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: Owner adds a product with sizes and it appears in the shop
    When I upload a 1200x900 photo
    And I add the product "T-shirt" priced "199000" in category "Clothes" with option "Size" values "S, M, L" and the uploaded photo
    Then GET "/shop" returns 200 containing "T-shirt"
    And GET "/shop/t-shirt" returns 200 containing "199,000"
    And the product "t-shirt" has 3 variants
    And GET "/shop/t-shirt" returns 200 containing "/uploads/"

  Scenario: A draft product is hidden from visitors
    When I add the draft product "Secret hat" priced "50000"
    Then GET "/shop/secret-hat" returns 404 containing "not found"

  Scenario: Visitors cannot open the shop admin
    When a visitor opens "/admin/shop/products"
    Then I am redirected to "/login"

  Scenario: Forged cross-site form posts are refused
    When another site posts a new product "Spam"
    Then the response status is 403
