@shop @browse
Feature: Shop browsing: categories, search and sorting

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed
    And the shop has the product "Cotton shirt" priced "250000" in category "Shirts" with no sizes and stock 5
    And the shop has the product "Wool hat" priced "120000" in category "Hats" with no sizes and stock 5
    And the shop has the product "Cheap socks" priced "50000" in category "Socks" with no sizes and stock 5
    And the store is published

  Scenario: A shopper browses one category
    Then GET "/shop/category/shirts" returns 200 containing "Cotton shirt"
    And GET "/shop/category/shirts" returns 200 not containing "Wool hat"
    And GET "/shop" returns 200 containing "Hats (1)"

  Scenario: Search finds products whatever the capitals of the text
    Then GET "/shop/search?q=WOOL" returns 200 containing "Wool hat"
    And GET "/shop/search?q=WOOL" returns 200 not containing "Cotton shirt"
    And GET "/shop/search?q=zzz" returns 200 containing "No products match your search."

  Scenario: Shoppers sort products by price
    Then a visitor sees "Cheap socks" before "Wool hat" on "/shop?sort=price-asc"
    And a visitor sees "Wool hat" before "Cotton shirt" on "/shop?sort=price-asc"
    And a visitor sees "Cotton shirt" before "Cheap socks" on "/shop?sort=price-desc"

  Scenario: An unknown category is not found
    Then GET "/shop/category/nothing-here" returns 404 containing "Not found"
