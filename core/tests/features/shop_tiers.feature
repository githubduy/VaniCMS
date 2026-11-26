@shop @tiers
Feature: Bulk prices by quantity

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the owner adds the product "Bolt" priced "50000" with stock "100" and the bulk prices "10: 40000; 50: 30000"
    And the store is published

  Scenario: Ten pieces pay the bulk price in the cart
    When a visitor adds 10 of "Bolt" to the cart
    Then the visitor's cart shows "400,000"

  Scenario: A single piece pays the normal price
    When a visitor adds 1 of "Bolt" to the cart
    Then the visitor's cart shows "50,000"

  Scenario: The product page lists the bulk prices
    Then GET "/shop/bolt" returns 200 containing "Bulk prices"
    And GET "/shop/bolt" returns 200 containing "30,000"
