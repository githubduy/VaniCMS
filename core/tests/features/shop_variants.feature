@shop @variants
Feature: Variants: a SKU and a photo for each size

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And I upload a 800x600 photo named "shirt-front.jpg"
    And I add the product "Cotton shirt" priced "250000" in category "Shirts" with option "Size" values "S, M" and the uploaded photo
    And the store is published

  Scenario: The owner gives a size its own SKU and photo
    When the owner sets the SKU of "Cotton shirt" size "M" to "CS-M" with the photo "shirt-front.jpg"
    Then the variant of "Cotton shirt" size "M" has the SKU "CS-M"
    And the variant of "Cotton shirt" size "M" shows the photo "shirt-front.jpg"

  Scenario: Search finds a product by its SKU
    When the owner sets the SKU of "Cotton shirt" size "M" to "CS-M"
    Then GET "/shop/search?q=cs-m" returns 200 containing "Cotton shirt"

  Scenario: The storefront lets the shopper choose a size, with its photo
    When the owner sets the SKU of "Cotton shirt" size "M" to "CS-M" with the photo "shirt-front.jpg"
    Then GET "/shop/cotton-shirt" returns 200 containing "variant-option"
    And GET "/shop/cotton-shirt" returns 200 containing "uploads/"

  Scenario: A SKU typed for two sizes is refused
    When the owner tries to give "Cotton shirt" sizes "S" and "M" the same SKU "CS-SAME"
    Then the response status is 422
    And the page contains "typed for two variants"

  Scenario: A SKU already used by another size is refused
    Given the owner sets the SKU of "Cotton shirt" size "M" to "CS-M"
    When the owner tries to set the SKU of "Cotton shirt" size "S" to "CS-M"
    Then the response status is 422
    And the page contains "already used by another variant"
