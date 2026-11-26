@shop @sample
Feature: The industrial sample loads with its photos

  Background:
    Given an empty data folder
    And VaniCMS starts with the shop plugin
    And setup is completed

  Scenario: The industrial sample brings its products and their photos
    When the owner loads the industrial sample with its photos
    And the store is published
    Then GET "/shop" returns 200 containing "M8 Hex Bolt, Stainless 304"
    And GET "/shop" returns 200 containing "Torque Wrench 1/2 in"
    And GET "/shop/category/fasteners" returns 200 containing "/uploads/"

  Scenario: The empty product list offers the sample with its photo script
    Then GET "/admin/shop/products" returns 200 containing "data-sample-url"
    And GET "/admin/shop/assets/sample.js" returns 200 containing "photo"

  Scenario: A sample photo shows its credit on the product page
    When the owner loads the industrial sample with its photos
    And the store is published
    Then GET "/shop/m8-hex-bolt-stainless-304" returns 200 containing "Dietmar Rabich, CC BY-SA 4.0"
